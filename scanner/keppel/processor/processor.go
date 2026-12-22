// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package processor

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/Khan/genqlient/graphql"
	"github.com/Masterminds/semver/v3"
	"github.com/cloudoperators/heureka/pkg/enrichment"
	"github.com/cloudoperators/heureka/pkg/util"
	"github.com/cloudoperators/heureka/scanners/keppel/client"
	"github.com/cloudoperators/heureka/scanners/keppel/models"
	"github.com/google/uuid"
	log "github.com/sirupsen/logrus"
	"golang.org/x/time/rate"
)

const (
	RottenVulnerabilityStatus = "Rotten"
	CleanVulnerabilityStatus  = "Clean"
)

type Processor struct {
	uuid                string
	tag                 string
	Client              *graphql.Client
	httpClient          *http.Client
	heurekaURL          string
	BatchSize           int
	CveDetailsUrl       string
	IssueRepositoryUrl  string
	IssueRepositoryName string
	IssueRepositoryId   string
	enricher            *enrichment.Enricher
}

func NewProcessor(cfg Config, tag string) *Processor {
	if cfg.BatchSize <= 0 {
		log.WithField("batchSize", cfg.BatchSize).
			Warn("HEUREKA_BATCH_SIZE must be > 0; clamping to 1")
		cfg.BatchSize = 1
	}

	httpClient := util.NewRateLimitedHTTPClient(
		rate.Limit(cfg.HeurekaRateLimit),
		cfg.HeurekaRateBurst,
		nil,
	)

	httpClient = util.WithAuth(httpClient, cfg.AuthToken)

	gClient := graphql.NewClient(cfg.HeurekaUrl, httpClient)
	return &Processor{
		Client:              &gClient,
		httpClient:          httpClient,
		heurekaURL:          cfg.HeurekaUrl,
		BatchSize:           cfg.BatchSize,
		uuid:                uuid.New().String(),
		tag:                 tag,
		IssueRepositoryName: cfg.IssueRepositoryName,
		IssueRepositoryUrl:  cfg.IssueRepositoryUrl,
		CveDetailsUrl:       cfg.CveDetailsUrl,
		enricher:            enrichment.NewEnricherFromConfig(cfg.Config),
	}
}

func (p *Processor) Setup() error {
	// Check if there is already an IssueRepository with the same name
	queryFilter := client.IssueRepositoryFilter{
		Name: []string{p.IssueRepositoryName},
	}
	listRepositoriesResp, err := client.GetIssueRepositories(
		context.TODO(),
		*p.Client,
		&queryFilter,
	)
	if err != nil {
		return err
	}

	if listRepositoriesResp.IssueRepositories.TotalCount == 0 {
		log.Warnf("There is no IssueRepository: %s", err)

		// Create new IssueRepository
		issueRepositoryInput := client.IssueRepositoryInput{
			Name: p.IssueRepositoryName,
			Url:  p.IssueRepositoryUrl,
		}
		issueMutationResp, err := client.CreateIssueRepository(
			context.TODO(),
			*p.Client,
			&issueRepositoryInput,
		)
		if err != nil {
			log.WithFields(log.Fields{
				"error": err,
			}).Error("Couldn't create new IssueRepository")
		}

		// Save IssueRepositoryId
		p.IssueRepositoryId = issueMutationResp.CreateIssueRepository.Id
		log.WithFields(log.Fields{
			"issueRepositoryId": p.IssueRepositoryId,
		}).Info("Created new IssueRepository")
	} else {
		// Extract IssueRepositoryId
		for _, ir := range listRepositoriesResp.IssueRepositories.Edges {
			log.Debugf("nodeId: %s", ir.Node.Id)
			p.IssueRepositoryId = ir.Node.Id
			break
		}
		log.Debugf("IssueRepositoryId: %s", p.IssueRepositoryId)
	}
	return nil
}

func (p *Processor) CreateScannerRun(ctx context.Context) error {
	_, err := client.CreateScannerRun(ctx, *p.Client, &client.ScannerRunInput{
		Uuid: p.uuid,
		Tag:  p.tag,
	})
	return err
}

func (p *Processor) CompleteScannerRun(ctx context.Context) error {
	_, err := client.CompleteScannerRun(ctx, *p.Client, p.uuid)
	return err
}

func (p *Processor) enrichDescription(ctx context.Context, cveID, raw, pkgName, installedVersion string) string {
	if p.enricher == nil {
		return raw
	}
	enriched, _ := p.enricher.Enrich(ctx, cveID, raw, pkgName, installedVersion)
	return enriched
}

func (p *Processor) ProcessRepository(
	registry string,
	account models.Account,
	repository models.Repository,
) (*client.Component, error) {
	r, err := client.CreateComponent(context.Background(), *p.Client, &client.ComponentInput{
		Ccrn:         fmt.Sprintf("%s/%s/%s", registry, account.Name, repository.Name),
		Organization: account.Name,
		Repository:   repository.Name,
		Url:          fmt.Sprintf("https://%s/%s/%s", registry, account.Name, repository.Name),
		Type:         client.ComponentTypeValuesContainerimage,
	})
	if err != nil {
		return nil, err
	}

	component := r.GetCreateComponent()

	log.WithFields(log.Fields{
		"componentId": component.Id,
		"component":   component,
	}).Info("Component created")

	return component, nil
}

func (p *Processor) ProcessManifest(
	manifest models.Manifest,
	componentId string,
) (*client.ComponentVersion, error) {
	r, err := client.CreateComponentVersion(
		context.Background(),
		*p.Client,
		&client.ComponentVersionInput{
			Version:     manifest.Digest,
			ComponentId: componentId,
			EndOfLife:   manifest.VulnerabilityStatus == RottenVulnerabilityStatus,
		},
	)
	if err != nil {
		log.WithError(err).Error("Error while creating component")
		return nil, err
	}

	componentVersion := r.GetCreateComponentVersion()

	log.WithFields(log.Fields{
		"componentVersionId": componentVersion.Id,
		"componentVersion":   componentVersion,
	}).Info("ComponentVersion created")

	return componentVersion, nil
}

// EnsureCandidateComponentVersion returns the ComponentVersion for a candidate (newer, not
// necessarily deployed) image version, creating it if absent. It is idempotent across scanner runs:
// a candidate is keyed by its digest (stored in Version), and Tag carries the human-readable version
// so the recommendations layer can match it. Unlike ProcessManifest it also records
// Tag/Repository/Organization.
func (p *Processor) EnsureCandidateComponentVersion(
	componentId, digest, tag, repository, organization string,
	endOfLife bool,
) (*client.ComponentVersion, error) {
	if existing, err := p.GetComponentVersions(componentId); err != nil {
		log.WithError(err).Warn("Could not list existing ComponentVersions; attempting create")
	} else {
		for _, cv := range existing {
			if cv.Version == digest {
				return cv, nil
			}
		}
	}

	r, err := client.CreateComponentVersion(
		context.Background(),
		*p.Client,
		&client.ComponentVersionInput{
			Version:      digest,
			ComponentId:  componentId,
			Tag:          tag,
			Repository:   repository,
			Organization: organization,
			EndOfLife:    endOfLife,
		},
	)
	if err != nil {
		log.WithError(err).Error("Error while creating candidate ComponentVersion")

		return nil, err
	}

	return r.GetCreateComponentVersion(), nil
}

func (p *Processor) ProcessReport(report models.TrivyReport, componentVersionId string) {
	ctx := context.Background()

	// Phase 0: classify vulnerabilities into known (already in Heureka) vs new.
	// seenCVE deduplicates across Results entries: a CVE seen more than once in
	// the same report is only created/linked once per componentVersion.
	seenCVE := make(map[string]struct{})
	var toCreate []newVuln
	var toLink []linkPair

	for _, result := range report.Results {
		for _, vulnerability := range result.Vulnerabilities {
			if _, seen := seenCVE[vulnerability.VulnerabilityID]; seen {
				continue
			}
			seenCVE[vulnerability.VulnerabilityID] = struct{}{}

			issue, err := p.GetIssue(vulnerability.VulnerabilityID)
			if err != nil {
				fields := log.Fields{
					"vulnerabilityID":    vulnerability.VulnerabilityID,
					"componentVersionID": componentVersionId,
					"report":             report.ArtifactName,
					"issueID":            "",
					"issuePrimaryName":   "",
				}
				if issue != nil {
					fields["issueID"] = issue.Id
					fields["issuePrimaryName"] = issue.PrimaryName
				}
				log.WithFields(fields).WithError(err).Error("Error while getting issue")
				continue
			}

			if issue == nil {
				if !strings.HasPrefix(strings.ToLower(vulnerability.VulnerabilityID), "cve") {
					log.WithFields(log.Fields{
						"vulnerabilityID": vulnerability.VulnerabilityID,
					}).Warning("VulnerabilityID does not start with 'CVE'")
					continue
				}
				cvssVector := ""
				if vulnerability.CVSS != nil {
					if nvd, ok := vulnerability.CVSS["nvd"]; ok {
						cvssVector = nvd.V3Vector
					}
				}
				toCreate = append(toCreate, newVuln{
					primaryName: vulnerability.VulnerabilityID,
					description: p.enrichDescription(ctx, vulnerability.VulnerabilityID, vulnerability.Description, vulnerability.PkgName, vulnerability.InstalledVersion),
					cvssVector:  cvssVector,
					severity:    vulnerability.Severity,
				})
			} else {
				toLink = append(toLink, linkPair{
					primaryName:        vulnerability.VulnerabilityID,
					issueId:            issue.Id,
					componentVersionId: componentVersionId,
				})
			}
		}
	}

	// Phase 1: batch-create Issues for new CVEs.
	createdIssues := p.batchCreateIssues(ctx, toCreate)

	// Phase 2: batch-create IssueVariants for the successfully created Issues.
	issueIDByName := make(map[string]string, len(createdIssues))
	var vulnsWithIssue []newVuln
	for _, v := range toCreate {
		if issue, ok := createdIssues[v.primaryName]; ok {
			issueIDByName[v.primaryName] = issue.Id
			vulnsWithIssue = append(vulnsWithIssue, v)
		}
	}
	variantFailed := p.batchCreateIssueVariants(ctx, vulnsWithIssue, issueIDByName)

	// Phase 3: batch-link all CVEs that have a resolved issue ID.
	// Mirrors the serial behaviour: skip linking if IssueVariant creation failed.
	for _, v := range vulnsWithIssue {
		if _, failed := variantFailed[v.primaryName]; failed {
			continue
		}
		toLink = append(toLink, linkPair{
			primaryName:        v.primaryName,
			issueId:            issueIDByName[v.primaryName],
			componentVersionId: componentVersionId,
		})
	}
	p.batchAddComponentVersionToIssue(ctx, toLink)

	if report.Metadata.OS != nil && report.Metadata.OS.Eosl {
		_, err := client.UpdateComponentVersion(
			ctx,
			*p.Client,
			componentVersionId,
			&client.ComponentVersionInput{
				EndOfLife: true,
			},
		)
		if err != nil {
			log.WithFields(log.Fields{
				"componentVersionId": componentVersionId,
			}).WithError(err).Error("Could not update ComponentVersion")
		}
	}
}

// GetAllComponents will fetch all available Components using pagination.
// pageSize specifies how many object we want to fetch in a row. Then we use cursor
// to fetch the next batch.
func (p *Processor) GetAllComponents(
	filter *client.ComponentFilter,
	pageSize int,
) ([]*client.ComponentAggregate, error) {
	var allComponents []*client.ComponentAggregate
	cursor := "" // Set initial cursor to ""

	for {
		// ListComponents also returns the ComponentVersions of each Component
		listComponentsResp, err := client.ListComponents(
			context.Background(),
			*p.Client,
			filter,
			pageSize,
			cursor,
		)
		if err != nil {
			return nil, fmt.Errorf("cannot list Components: %w", err)
		}

		if len(listComponentsResp.Components.Edges) == 0 {
			break
		}

		for _, edge := range listComponentsResp.Components.Edges {
			allComponents = append(allComponents, edge.Node)
		}

		if len(listComponentsResp.Components.Edges) < pageSize {
			break
		}

		// Update cursor for the next iteration
		cursor = listComponentsResp.Components.Edges[len(listComponentsResp.Components.Edges)-1].Cursor
	}
	return allComponents, nil
}

func (p *Processor) GetComponentVersions(componentId string) ([]*client.ComponentVersion, error) {
	listCompVersionResp, err := client.ListComponentVersions(
		context.Background(),
		*p.Client,
		&client.ComponentVersionFilter{
			ComponentId: []string{componentId},
		},
	)
	if err != nil {
		return nil, fmt.Errorf("cannot list ComponentVersions: %w", err)
	}

	var componentVersions []*client.ComponentVersion
	if len(listCompVersionResp.ComponentVersions.Edges) > 0 {
		for _, cv := range listCompVersionResp.GetComponentVersions().Edges {
			componentVersions = append(componentVersions, cv.GetNode())
		}
	}

	return componentVersions, nil
}

func (p *Processor) GetIssue(primaryName string) (*client.Issue, error) {
	r, err := client.ListIssues(context.Background(), *p.Client, &client.IssueFilter{
		PrimaryName: []string{primaryName},
	}, 1)
	if err != nil {
		return nil, err
	}

	var issue *client.Issue
	if len(r.Issues.Edges) > 0 {
		issue = r.Issues.Edges[0].GetNode()
	}

	return issue, nil
}

func (p *Processor) CreateIssue(primaryName string, description string) (*client.Issue, error) {
	r, err := client.CreateIssue(context.Background(), *p.Client, &client.IssueInput{
		PrimaryName: primaryName,
		Description: description,
		Type:        "Vulnerability",
		Uuid:        p.uuid,
	})
	if err != nil {
		return nil, err
	}

	issue := r.GetCreateIssue()

	log.WithFields(log.Fields{
		"issueId": issue.Id,
		"issue":   issue,
	}).Info("Issue created")

	return issue, nil
}

func (p *Processor) CreateIssueVariant(
	secondaryName string,
	description string,
	issueId string,
	vector string,
	severity string,
) (*client.IssueVariant, error) {
	severityValue := models.GetSeverityValue(severity)
	r, err := client.CreateIssueVariant(context.Background(), *p.Client, &client.IssueVariantInput{
		SecondaryName:     secondaryName,
		Description:       description,
		ExternalUrl:       p.CveDetailsUrl + secondaryName,
		IssueId:           issueId,
		IssueRepositoryId: p.IssueRepositoryId,
		Severity: &client.SeverityInput{
			Vector: vector,
			Rating: severityValue,
		},
	})
	if err != nil {
		return nil, fmt.Errorf(
			"secondaryName: %s, issueId: %s, severity: %s %w",
			secondaryName,
			issueId,
			severity,
			err,
		)
	}

	issueVariant := r.GetCreateIssueVariant()

	log.WithFields(log.Fields{
		"issueVariantId": issueVariant.Id,
	}).Info("IssueVariant created")

	return issueVariant, nil
}

// HighestSemverTag returns the highest semantic-version tag name among the
// given registry tags. Tags that do not parse as a semantic version (e.g.
// floating tags like "latest" or digest-style tags) are ignored *here*: this
// helper only computes the human-readable "latest version" string for the
// semver case. Handling of "latest"/non-semver images lives in
// ResolveVersionStatus, which falls back to the "latest" tag. It returns an
// empty string when no tag parses as a semantic version.
func HighestSemverTag(tags []models.Tag) string {
	var highest *semver.Version
	highestName := ""

	for _, tag := range tags {
		v, err := semver.NewVersion(tag.Name)
		if err != nil {
			continue
		}
		if highest == nil || v.GreaterThan(highest) {
			highest = v
			highestName = tag.Name
		}
	}

	return highestName
}

// OutdatedFromSemver reports whether current is behind latest when both parse as
// semantic versions. It returns nil when the comparison is not meaningful: when
// either side is empty or does not parse as a semantic version (e.g. the running
// digest carries no semver tag, or the registry publishes none). This mirrors the
// backend's entity.IsVersionOutdated so the scanner only ever sends a definitive
// verdict and leaves everything else for the backend to decide.
func OutdatedFromSemver(current, latest string) *bool {
	if current == "" || latest == "" {
		return nil
	}

	currentVersion, err := semver.NewVersion(current)
	if err != nil {
		return nil
	}

	latestVersion, err := semver.NewVersion(latest)
	if err != nil {
		return nil
	}

	outdated := latestVersion.GreaterThan(currentVersion)
	return &outdated
}

// OutdatedForDigest reports whether the running image identified by runningDigest
// is behind the repository's highest semantic version. It resolves the running
// digest to the highest semver tag its own manifest carries in the registry
// listing — so a workload pinned to a floating tag (e.g. "latest") is still
// compared by the semver its digest actually maps to — and compares that against
// latestVersion. It returns nil when the digest is absent from the listing (e.g.
// an untagged multi-arch child, a foreign registry, or a GC'd digest) or when the
// comparison is not meaningful (see OutdatedFromSemver).
func OutdatedForDigest(manifests []models.Manifest, runningDigest string, latestVersion string) *bool {
	for i := range manifests {
		if manifests[i].Digest == runningDigest {
			return OutdatedFromSemver(HighestSemverTag(manifests[i].Tags), latestVersion)
		}
	}
	return nil
}

// LatestTagDigest returns the digest of the manifest currently carrying the
// "latest" tag, or an empty string when no manifest in the listing is tagged
// "latest".
func LatestTagDigest(manifests []models.Manifest) string {
	for i := range manifests {
		for _, t := range manifests[i].Tags {
			if t.Name == "latest" {
				return manifests[i].Digest
			}
		}
	}
	return ""
}

// VersionStatus is the result of comparing a running image against the registry:
// the version string to display as "latest available" and whether the running
// image is outdated (nil when not determinable).
type VersionStatus struct {
	LatestVersion string
	IsOutdated    *bool
}

// ResolveVersionStatus decides, for a running image identified by runningDigest,
// the latest available version to display and whether the running image is
// outdated. It prefers semantic versioning and falls back to the "latest" tag:
//
//  1. Semver: compare the repository's highest semver tag against the running
//     digest's own highest semver tag (so a workload on a floating tag whose
//     digest also carries a semver is still compared by version).
//  2. No-semver fallback: when the running image carries no comparable semver,
//     compare the running digest against the digest currently tagged "latest".
//     If they differ, the running image is reported outdated.
//
// NOTE: a digest is a content hash, so the fallback detects "different", not
// strictly "newer": a "latest" tag re-pointed to an older image (a rollback
// pushed as "latest"), or a multi-arch index-vs-child digest mismatch, yields a
// false "outdated". This is a deliberate trade-off — semver plus the "latest" tag
// cover the common cases without extra registry round-trips or build-time logic.
//
// IsOutdated is nil when neither path can decide (no comparable semver and no
// "latest" tag); the scanner then omits it so the backend keeps its own
// derivation.
func ResolveVersionStatus(manifests []models.Manifest, runningDigest string) VersionStatus {
	var allTags []models.Tag
	for i := range manifests {
		allTags = append(allTags, manifests[i].Tags...)
	}
	semverLatest := HighestSemverTag(allTags)

	if verdict := OutdatedForDigest(manifests, runningDigest, semverLatest); verdict != nil {
		return VersionStatus{LatestVersion: semverLatest, IsOutdated: verdict}
	}

	latestDigest := LatestTagDigest(manifests)
	if latestDigest == "" {
		return VersionStatus{LatestVersion: semverLatest}
	}

	outdated := latestDigest != runningDigest
	status := VersionStatus{LatestVersion: semverLatest, IsOutdated: &outdated}
	if outdated && semverLatest == "" {
		// No semver anywhere to name the target, so report the "latest" digest.
		status.LatestVersion = latestDigest
	}
	return status
}

// UpdateComponentVersionLatestVersion records the highest semantic-version tag
// currently available in the registry for a ComponentVersion. endOfLife is
// passed through because ComponentVersionInput.endOfLife has no omitempty and
// would otherwise reset the stored flag to false. isOutdated is sent only when
// the scanner could determine a definitive verdict (non-nil); a nil value is
// omitted from the mutation so the backend keeps its own derivation.
func (p *Processor) UpdateComponentVersionLatestVersion(
	ctx context.Context,
	componentVersionId string,
	latestVersion string,
	isOutdated *bool,
	endOfLife bool,
) error {
	_, err := client.UpdateComponentVersion(
		ctx,
		*p.Client,
		componentVersionId,
		&client.ComponentVersionInput{
			LatestVersion: &latestVersion,
			IsOutdated:    isOutdated,
			EndOfLife:     endOfLife,
		},
	)
	if err != nil {
		log.WithFields(log.Fields{
			"componentVersionId": componentVersionId,
			"latestVersion":      latestVersion,
		}).WithError(err).Error("Could not update ComponentVersion latest version")
		return err
	}

	log.WithFields(log.Fields{
		"componentVersionId": componentVersionId,
		"latestVersion":      latestVersion,
	}).Info("Updated ComponentVersion latest version")
	return nil
}
