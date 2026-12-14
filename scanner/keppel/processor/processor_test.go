// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package processor_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/cloudoperators/heureka/scanners/keppel/models"
	"github.com/cloudoperators/heureka/scanners/keppel/processor"
)

func TestProcessor(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Processor.Keppel Processor Suite")
}

func tags(names ...string) []models.Tag {
	t := make([]models.Tag, 0, len(names))
	for _, n := range names {
		t = append(t, models.Tag{Name: n})
	}
	return t
}

func boolPtr(b bool) *bool {
	return &b
}

var _ = Describe("HighestSemverTag", func() {
	DescribeTable(
		"returns the highest semantic-version tag, ignoring non-semver tags",
		func(input []models.Tag, expected string) {
			Expect(processor.HighestSemverTag(input)).To(Equal(expected))
		},

		Entry("picks the highest of several semver tags",
			tags("v1.2.3", "v1.3.0", "v1.2.9"), "v1.3.0"),
		Entry("ignores floating and digest tags",
			tags("latest", "v1.2.3", "sha-abc123", "v1.4.0"), "v1.4.0"),
		Entry("handles mixed v-prefixed and bare semver",
			tags("1.2.3", "v1.2.4"), "v1.2.4"),
		Entry("returns empty when no tag parses as semver",
			tags("latest", "stable", "edge"), ""),
		Entry("returns empty for no tags",
			tags(), ""),
		Entry("single semver tag",
			tags("v2.0.0"), "v2.0.0"),
	)
})

var _ = Describe("OutdatedFromSemver", func() {
	DescribeTable(
		"returns a verdict only when both current and latest parse as semver",
		func(current string, latest string, expected *bool) {
			got := processor.OutdatedFromSemver(current, latest)
			if expected == nil {
				Expect(got).To(BeNil())
			} else {
				Expect(got).NotTo(BeNil())
				Expect(*got).To(Equal(*expected))
			}
		},

		Entry("outdated when current is behind latest",
			"v1.2.3", "v1.4.0", boolPtr(true)),
		Entry("up to date when current equals latest",
			"v1.4.0", "v1.4.0", boolPtr(false)),
		Entry("not outdated when current is ahead of latest",
			"v1.5.0", "v1.4.0", boolPtr(false)),
		Entry("mixed v-prefixed and bare semver still compares",
			"1.2.3", "v1.4.0", boolPtr(true)),
		Entry("nil when current is empty (digest carries no semver tag)",
			"", "v1.4.0", nil),
		Entry("nil when latest is empty (repo publishes no semver)",
			"v1.2.3", "", nil),
		Entry("nil when current is a floating tag",
			"latest", "v1.4.0", nil),
		Entry("nil when latest is non-semver",
			"v1.2.3", "stable", nil),
	)
})

var _ = Describe("OutdatedForDigest", func() {
	manifests := []models.Manifest{
		{
			Digest: "sha256:index",
			Tags:   []models.Tag{{Name: "latest"}, {Name: "1.2.3"}},
		},
		{
			Digest: "sha256:newest",
			Tags:   []models.Tag{{Name: "2.3.1"}},
		},
		{
			Digest: "sha256:untagged",
			Tags:   nil,
		},
	}

	DescribeTable(
		"resolves the running digest to its semver and compares against latest",
		func(runningDigest string, latest string, expected *bool) {
			got := processor.OutdatedForDigest(manifests, runningDigest, latest)
			if expected == nil {
				Expect(got).To(BeNil())
			} else {
				Expect(got).NotTo(BeNil())
				Expect(*got).To(Equal(*expected))
			}
		},

		Entry("digest tagged latest+1.2.3 is outdated vs 2.3.1",
			"sha256:index", "2.3.1", boolPtr(true)),
		Entry("digest that is itself the newest is up to date",
			"sha256:newest", "2.3.1", boolPtr(false)),
		Entry("nil when the running digest is untagged (e.g. multi-arch child)",
			"sha256:untagged", "2.3.1", nil),
		Entry("nil when the running digest is absent from the listing",
			"sha256:missing", "2.3.1", nil),
		Entry("nil when the repo has no semver (latest empty)",
			"sha256:index", "", nil),
	)
})

var _ = Describe("LatestTagDigest", func() {
	It("returns the digest of the manifest tagged latest", func() {
		manifests := []models.Manifest{
			{Digest: "sha256:a", Tags: []models.Tag{{Name: "1.0.0"}}},
			{Digest: "sha256:b", Tags: []models.Tag{{Name: "stable"}, {Name: "latest"}}},
		}
		Expect(processor.LatestTagDigest(manifests)).To(Equal("sha256:b"))
	})

	It("returns empty when no manifest is tagged latest", func() {
		manifests := []models.Manifest{
			{Digest: "sha256:a", Tags: []models.Tag{{Name: "1.0.0"}}},
			{Digest: "sha256:b", Tags: []models.Tag{{Name: "stable"}}},
		}
		Expect(processor.LatestTagDigest(manifests)).To(Equal(""))
	})
})

var _ = Describe("ResolveVersionStatus", func() {
	expectOutdated := func(st processor.VersionStatus, wantVersion string, wantOutdated *bool) {
		Expect(st.LatestVersion).To(Equal(wantVersion))
		if wantOutdated == nil {
			Expect(st.IsOutdated).To(BeNil())
		} else {
			Expect(st.IsOutdated).NotTo(BeNil())
			Expect(*st.IsOutdated).To(Equal(*wantOutdated))
		}
	}

	Context("semver path (running digest carries a semver tag)", func() {
		manifests := []models.Manifest{
			{Digest: "sha256:run", Tags: []models.Tag{{Name: "latest"}, {Name: "1.2.3"}}},
			{Digest: "sha256:newest", Tags: []models.Tag{{Name: "2.3.1"}}},
		}
		It("reports the highest semver as the version and compares by semver", func() {
			expectOutdated(processor.ResolveVersionStatus(manifests, "sha256:run"), "2.3.1", boolPtr(true))
		})
	})

	Context("no-semver fallback (digest-diff against the latest tag)", func() {
		// No semver anywhere: running digest tagged only a floating/word tag.
		manifests := []models.Manifest{
			{Digest: "sha256:run", Tags: []models.Tag{{Name: "stable"}}},
			{Digest: "sha256:latest", Tags: []models.Tag{{Name: "latest"}}},
		}
		It("flags outdated and reports the latest digest when it differs", func() {
			expectOutdated(processor.ResolveVersionStatus(manifests, "sha256:run"), "sha256:latest", boolPtr(true))
		})
		It("reports up to date when the running digest is the latest", func() {
			expectOutdated(processor.ResolveVersionStatus(manifests, "sha256:latest"), "", boolPtr(false))
		})
		It("is nil (unknown) when there is no latest tag", func() {
			noLatest := []models.Manifest{
				{Digest: "sha256:run", Tags: []models.Tag{{Name: "stable"}}},
				{Digest: "sha256:other", Tags: []models.Tag{{Name: "edge"}}},
			}
			expectOutdated(processor.ResolveVersionStatus(noLatest, "sha256:run"), "", nil)
		})
	})

	Context("repo publishes semver but the running image carries none", func() {
		// Running an old/untagged digest; repo has semver and a latest tag.
		manifests := []models.Manifest{
			{Digest: "sha256:latest", Tags: []models.Tag{{Name: "latest"}, {Name: "2.3.1"}}},
		}
		It("prefers the semver string over the raw digest when outdated", func() {
			expectOutdated(processor.ResolveVersionStatus(manifests, "sha256:old"), "2.3.1", boolPtr(true))
		})
	})
})
