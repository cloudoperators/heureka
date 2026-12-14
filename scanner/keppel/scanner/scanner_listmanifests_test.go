// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package scanner_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/time/rate"

	"github.com/cloudoperators/heureka/scanners/keppel/models"
	"github.com/cloudoperators/heureka/scanners/keppel/processor"
	"github.com/cloudoperators/heureka/scanners/keppel/scanner"
)

// This exercises the keppel scanner's real HTTP listing path end to end against a
// stand-in Keppel server: ListManifests must preserve each manifest's digest and
// tags across pagination, and the resolution main.go performs
// (processor.OutdatedForDigest over that listing) must flag a floating-tag
// workload by the semver its digest actually carries.
var _ = Describe("ListManifests + OutdatedForDigest integration", func() {
	var (
		server      *httptest.Server
		testScanner *scanner.Scanner
	)

	BeforeEach(func() {
		// Two pages, so the pagination/marker loop is exercised. The "index"
		// manifest carries both a floating "latest" and an older semver; "newest"
		// carries the highest semver; "untagged" mimics a multi-arch child.
		page1 := models.ManifestResponse{
			Truncated: true,
			Manifests: []models.Manifest{
				{Digest: "sha256:index", Tags: []models.Tag{{Name: "latest"}, {Name: "1.2.3"}}},
				{Digest: "sha256:mid", Tags: []models.Tag{{Name: "2.0.5"}}},
			},
		}
		page2 := models.ManifestResponse{
			Truncated: false,
			Manifests: []models.Manifest{
				{Digest: "sha256:newest", Tags: []models.Tag{{Name: "2.3.1"}}},
				{Digest: "sha256:untagged", Tags: nil},
			},
		}

		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "_manifests") {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("marker") == "" {
				_ = json.NewEncoder(w).Encode(page1)
			} else {
				_ = json.NewEncoder(w).Encode(page2)
			}
		}))

		testScanner = &scanner.Scanner{
			KeppelBaseUrl:    server.URL,
			AuthToken:        "test-token",
			HTTPClient:       server.Client(),
			RateLimiter:      rate.NewLimiter(rate.Inf, 1),
			TrivyRateLimiter: rate.NewLimiter(rate.Inf, 1),
		}
	})

	AfterEach(func() {
		server.Close()
	})

	It("preserves digests and tags across pagination", func() {
		manifests, err := testScanner.ListManifests("acc", "repo")
		Expect(err).To(BeNil())
		Expect(manifests).To(HaveLen(4))

		byDigest := map[string][]models.Tag{}
		for _, m := range manifests {
			byDigest[m.Digest] = m.Tags
		}
		Expect(byDigest).To(HaveKey("sha256:index"))
		Expect(byDigest).To(HaveKey("sha256:newest"))
		Expect(byDigest).To(HaveKey("sha256:untagged"))

		names := make([]string, 0)
		for _, t := range byDigest["sha256:index"] {
			names = append(names, t.Name)
		}
		Expect(names).To(ContainElements("latest", "1.2.3"))
	})

	It("flags a floating-tag workload by the semver its digest carries", func() {
		manifests, err := testScanner.ListManifests("acc", "repo")
		Expect(err).To(BeNil())

		// Mirror main.go: repo-wide highest semver, then per-digest verdict.
		var allTags []models.Tag
		for _, m := range manifests {
			allTags = append(allTags, m.Tags...)
		}
		latestVersion := processor.HighestSemverTag(allTags)
		Expect(latestVersion).To(Equal("2.3.1"))

		// Running the "index" digest (deployed as :latest) resolves to 1.2.3 < 2.3.1.
		outdated := processor.OutdatedForDigest(manifests, "sha256:index", latestVersion)
		Expect(outdated).NotTo(BeNil())
		Expect(*outdated).To(BeTrue())

		// Running the newest digest is up to date.
		upToDate := processor.OutdatedForDigest(manifests, "sha256:newest", latestVersion)
		Expect(upToDate).NotTo(BeNil())
		Expect(*upToDate).To(BeFalse())

		// Untagged child digest and absent digest are both "unknown".
		Expect(processor.OutdatedForDigest(manifests, "sha256:untagged", latestVersion)).To(BeNil())
		Expect(processor.OutdatedForDigest(manifests, "sha256:absent", latestVersion)).To(BeNil())

		// ResolveVersionStatus (what main.go actually calls) over the same fetch.
		st := processor.ResolveVersionStatus(manifests, "sha256:index")
		Expect(st.LatestVersion).To(Equal("2.3.1"))
		Expect(st.IsOutdated).NotTo(BeNil())
		Expect(*st.IsOutdated).To(BeTrue())
	})
})

// A pure-no-semver repo: the listing carries only a floating "latest" tag, so the
// scanner must fall back to comparing the running digest against the latest-tagged
// digest (and report the latest digest as the available version).
var _ = Describe("ResolveVersionStatus over a no-semver listing", func() {
	var (
		server      *httptest.Server
		testScanner *scanner.Scanner
	)

	BeforeEach(func() {
		resp := models.ManifestResponse{
			Truncated: false,
			Manifests: []models.Manifest{
				{Digest: "sha256:current", Tags: []models.Tag{{Name: "latest"}}},
				{Digest: "sha256:old", Tags: []models.Tag{{Name: "stable"}}},
			},
		}
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "_manifests") {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		}))
		testScanner = &scanner.Scanner{
			KeppelBaseUrl:    server.URL,
			AuthToken:        "test-token",
			HTTPClient:       server.Client(),
			RateLimiter:      rate.NewLimiter(rate.Inf, 1),
			TrivyRateLimiter: rate.NewLimiter(rate.Inf, 1),
		}
	})

	AfterEach(func() { server.Close() })

	It("flags a no-semver workload whose digest differs from the latest tag", func() {
		manifests, err := testScanner.ListManifests("acc", "repo")
		Expect(err).To(BeNil())

		// Running an old digest while "latest" points elsewhere → outdated, and the
		// latest digest is reported as the available version (no semver to name it).
		st := processor.ResolveVersionStatus(manifests, "sha256:old")
		Expect(st.IsOutdated).NotTo(BeNil())
		Expect(*st.IsOutdated).To(BeTrue())
		Expect(st.LatestVersion).To(Equal("sha256:current"))

		// Running the current latest digest → up to date.
		stCurrent := processor.ResolveVersionStatus(manifests, "sha256:current")
		Expect(stCurrent.IsOutdated).NotTo(BeNil())
		Expect(*stCurrent.IsOutdated).To(BeFalse())
	})
})
