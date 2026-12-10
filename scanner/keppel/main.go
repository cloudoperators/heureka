// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sync"

	"github.com/cloudoperators/heureka/scanners/keppel/client"
	"github.com/cloudoperators/heureka/scanners/keppel/models"
	"github.com/cloudoperators/heureka/scanners/keppel/processor"
	"github.com/cloudoperators/heureka/scanners/keppel/scanner"
	"github.com/kelseyhightower/envconfig"
	log "github.com/sirupsen/logrus"
)

var invalidStatuses = map[string]struct{}{
	"Unsupported": {},
	"Pending":     {},
	"Error":       {},
	"Clean":       {},
}

type Config struct {
	LogLevel string `envconfig:"LOG_LEVEL" default:"debug" required:"true" json:"-"`
}

// ManifestInfo groups related manifest information
type ManifestInfo struct {
	ComponentID      string
	ComponentVersion *client.ComponentVersion
	Account          string
	Repository       string
	Digest           string
}

func init() {
	// Log as JSON instead of the default ASCII formatter.
	log.SetFormatter(&log.JSONFormatter{})

	// Output to stdout instead of the default stderr
	// Can be any io.Writer, see below for File example
	log.SetOutput(os.Stdout)

	var cfg Config
	err := envconfig.Process("heureka", &cfg)
	if err != nil {
		log.WithError(err).Fatal("Error while reading env config")
	}

	level, err := log.ParseLevel(cfg.LogLevel)
	if err != nil {
		log.WithError(err).Fatal("Error while parsing log level")
	}

	// Only log the warning severity or above.
	log.SetLevel(level)
}

func main() {
	var scannerCfg scanner.Config
	err := envconfig.Process("heureka", &scannerCfg)
	if err != nil {
		log.WithError(err).Fatal("Error while reading env config for scanner")
	}

	var processorCfg processor.Config
	err = envconfig.Process("heureka", &processorCfg)
	if err != nil {
		log.WithError(err).Fatal("Error while reading env config for processor")
	}

	keppelScanner := scanner.NewScanner(scannerCfg)
	keppelProcessor := processor.NewProcessor(processorCfg, "Keppel")

	err = keppelScanner.Setup()
	if err != nil {
		log.WithError(err).Fatal("Error during scanner setup")
	}

	err = keppelProcessor.Setup()
	if err != nil {
		log.WithFields(log.Fields{
			"error": err,
		}).Error("Couldn't setup new processor")
	}

	// Get components and correponding componentVersions
	components, err := keppelProcessor.GetAllComponents(nil, 100)
	if err != nil {
		log.WithError(err).Fatal("cannot list Components")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	keppelProcessor.CreateScannerRun(ctx)

	processConcurrently(ctx, components, keppelScanner, keppelProcessor)

	keppelProcessor.CompleteScannerRun(ctx)
}

func processConcurrently(
	ctx context.Context,
	components []*client.ComponentAggregate,
	keppelScanner *scanner.Scanner,
	keppelProcessor *processor.Processor,
) {
	maxWorkers := runtime.GOMAXPROCS(0)
	componentCh := make(chan *client.ComponentAggregate, len(components))
	errorCh := make(chan error, len(components))
	var wg sync.WaitGroup

	// Start worker goroutines
	for i := 0; i < maxWorkers; i++ {
		wg.Add(1)
		go func(errors chan error) {
			defer wg.Done()
			for comp := range componentCh {
				select {
				case <-ctx.Done():
					return
				default:
					if err := processComponent(
						ctx,
						comp,
						keppelScanner,
						keppelProcessor,
					); err != nil {
						errors <- err
					}
				}
			}
		}(errorCh)
	}

	// Feed components to workers
	for _, comp := range components {
		componentCh <- comp
	}
	close(componentCh)

	// Wait for all workers to finish
	wg.Wait()
	close(errorCh)

	// Log all errors
	for err := range errorCh {
		log.WithError(err).Error("Error occurred during processing")
	}
}

func processComponent(
	ctx context.Context,
	comp *client.ComponentAggregate,
	keppelScanner *scanner.Scanner,
	keppelProcessor *processor.Processor,
) error {
	log.Infof("Processing component: %s", comp.Ccrn)

	imageInfo, err := keppelScanner.ExtractImageInfo(comp.Ccrn)
	if err != nil {
		return fmt.Errorf("cannot extract image information from component ccrn: %w", err)
	}

	// Determine the highest semantic-version tag currently available in the
	// registry for this image and record it on every ComponentVersion, so the
	// API can report whether a running version is outdated. This is done before
	// manifest processing so a later end-of-life update is not overwritten.
	// Skip this entirely for components whose CCRN points to a different
	// registry: ListTags always queries the configured Keppel instance, so
	// querying it for a foreign-registry path would write that instance's
	// latest tag onto an unrelated component.
	if !keppelScanner.OwnsRegistry(imageInfo.Registry) {
		log.WithFields(log.Fields{
			"registry":  imageInfo.Registry,
			"component": comp.Ccrn,
		}).Debug("Skipping latest-version update: component belongs to a different registry")
	} else {
		manifests, err := keppelScanner.ListManifests(imageInfo.Account, imageInfo.FullRepository())
		if err != nil {
			log.WithFields(log.Fields{
				"account":    imageInfo.Account,
				"repository": imageInfo.FullRepository(),
			}).WithError(err).Warn("Could not list manifests; skipping latest-version update for component")
		} else {
			for _, cv := range comp.ComponentVersions.Edges {
				// Prefer semver; fall back to a digest-diff against the "latest"
				// tag for images that carry no comparable semver. See
				// processor.ResolveVersionStatus for the exact rules and the
				// accepted "different != newer" limitation of the fallback.
				st := processor.ResolveVersionStatus(manifests, cv.Node.Version)
				if err := keppelProcessor.UpdateComponentVersionLatestVersion(
					ctx,
					cv.Node.Id,
					st.LatestVersion,
					st.IsOutdated,
					cv.Node.EndOfLife,
				); err != nil {
					log.WithError(err).Error("Could not update ComponentVersion latest version")
				}
			}

			// Scan the candidate (highest-semver) version itself so Heureka has its
			// vulnerability set — the proof that an upgrade actually resolves a CVE.
			var allTags []models.Tag
			for _, m := range manifests {
				allTags = append(allTags, m.Tags...)
			}

			latestVersion := processor.HighestSemverTag(allTags)
			if keppelScanner.ScanCandidateVersions && latestVersion != "" {
				if err := scanCandidateVersion(
					imageInfo, comp.Id, latestVersion, manifests, keppelScanner, keppelProcessor,
				); err != nil {
					log.WithFields(log.Fields{
						"component":     comp.Ccrn,
						"latestVersion": latestVersion,
					}).WithError(err).Warn("Could not scan candidate (latest) version")
				}
			}
		}
	}

	for _, cv := range comp.ComponentVersions.Edges {
		manifestInfo := ManifestInfo{
			ComponentID:      comp.Id,
			ComponentVersion: cv.Node,
			Account:          imageInfo.Account,
			Repository:       imageInfo.FullRepository(),
			Digest:           cv.Node.Version,
		}

		if err := HandleImageManifests(
			ctx,
			manifestInfo,
			keppelScanner,
			keppelProcessor,
		); err != nil {
			return err
		}
	}
	return nil
}

func HandleImageManifests(
	ctx context.Context,
	info ManifestInfo,
	keppelScanner *scanner.Scanner,
	keppelProcessor *processor.Processor,
) error {
	manifest, err := keppelScanner.GetManifest(info.Account, info.Repository, info.Digest)
	if err != nil {
		return fmt.Errorf(
			"couldn't get manifest for account: %s, repository: %s: %w",
			info.Account,
			info.Repository,
			err,
		)
	}

	// If manifest contains children, it's a multi-arch image
	// in that case the parent manifest doesn't have a manifest
	if len(manifest.Children) == 0 && isVulnerabilityStatusValid(manifest.VulnerabilityStatus) {
		trivyReport, err := keppelScanner.GetTrivyReport(info.Account, info.Repository, info.Digest)
		if err != nil {
			return fmt.Errorf(
				"couldn't get trivy report for account: %s, repository: %s: %w",
				info.Account,
				info.Repository,
				err,
			)
		}

		if trivyReport == nil {
			return fmt.Errorf("trivy report is nil")
		}

		keppelProcessor.ProcessReport(*trivyReport, info.ComponentVersion.Id)
	}

	for _, childManifest := range manifest.Children {
		// Skip non-amd64 architectures
		if childManifest.Platform.Architecture != "amd64" {
			continue
		}
		childInfo := ManifestInfo{
			Account:          info.Account,
			Repository:       info.Repository,
			ComponentID:      info.ComponentID,
			ComponentVersion: info.ComponentVersion,
			Digest:           childManifest.Digest,
		}
		HandleImageManifests(ctx, childInfo, keppelScanner, keppelProcessor)
	}
	return nil
}

// scanCandidateVersion ingests the vulnerability data of the candidate (highest-semver) version so
// a recommendation can prove whether upgrading to it resolves a CVE. The report comes from Keppel's
// existing per-digest Trivy endpoint — the candidate is already a manifest in the registry. The
// manifest's VulnerabilityStatus decides the outcome:
//   - scored (Low..Critical/Rotten): create the candidate ComponentVersion and ingest its report.
//   - Clean: create the ComponentVersion with no issue links (clean by construction).
//   - Pending/Error/Unsupported: do NOT create a ComponentVersion — an empty one would be
//     indistinguishable from "clean" and produce a false fix claim; leave it for a later run.
func scanCandidateVersion(
	imageInfo scanner.ImageInfo,
	componentId string,
	latestTag string,
	manifests []models.Manifest,
	keppelScanner *scanner.Scanner,
	keppelProcessor *processor.Processor,
) error {
	var listed *models.Manifest
	for i := range manifests {
		for _, t := range manifests[i].Tags {
			if t.Name == latestTag {
				listed = &manifests[i]

				break
			}
		}

		if listed != nil {
			break
		}
	}

	if listed == nil {
		return nil // the latest tag is not among the listed manifests
	}

	account := imageInfo.Account
	repo := imageInfo.FullRepository()

	// Resolve to a concrete single-arch manifest (authoritative status + digest).
	manifest, err := keppelScanner.GetManifest(account, repo, listed.Digest)
	if err != nil {
		return fmt.Errorf("couldn't get candidate manifest: %w", err)
	}

	targetDigest := listed.Digest
	status := manifest.VulnerabilityStatus

	if len(manifest.Children) > 0 {
		var child *models.Manifest
		for i := range manifest.Children {
			if manifest.Children[i].Platform.Architecture == "amd64" {
				child = &manifest.Children[i]

				break
			}
		}

		if child == nil {
			return nil // no amd64 child to scan
		}

		childManifest, err := keppelScanner.GetManifest(account, repo, child.Digest)
		if err != nil {
			return fmt.Errorf("couldn't get candidate child manifest: %w", err)
		}

		targetDigest = child.Digest
		status = childManifest.VulnerabilityStatus
	}

	// Pending/Error/Unsupported: no usable scan yet — do not create a ComponentVersion.
	if status != processor.CleanVulnerabilityStatus && !isVulnerabilityStatusValid(status) {
		return nil
	}

	candidate, err := keppelProcessor.EnsureCandidateComponentVersion(
		componentId,
		targetDigest,
		latestTag,
		repo,
		imageInfo.Organization,
		status == processor.RottenVulnerabilityStatus,
	)
	if err != nil {
		return err
	}

	// Clean: the candidate carries no vulnerabilities — nothing to ingest.
	if status == processor.CleanVulnerabilityStatus {
		return nil
	}

	trivyReport, err := keppelScanner.GetTrivyReport(account, repo, targetDigest)
	if err != nil {
		return fmt.Errorf("couldn't get candidate trivy report: %w", err)
	}

	if trivyReport == nil {
		return fmt.Errorf("candidate trivy report is nil")
	}

	keppelProcessor.ProcessReport(*trivyReport, candidate.Id)

	return nil
}

func isVulnerabilityStatusValid(status string) bool {
	_, invalid := invalidStatuses[status]
	return !invalid
}
