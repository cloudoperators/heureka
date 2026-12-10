// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package entity

// A Recommendation is a derived, read-time insight: a pattern detected across the fleet plus the
// single highest-leverage action that resolves it. It is NOT persisted and is distinct from
// Remediation (which records an action already taken).

type RecommendationKind string

const (
	RecommendationKindSystemicCVE      RecommendationKind = "systemic_cve"
	RecommendationKindComponentUpgrade RecommendationKind = "component_upgrade"
)

func (e RecommendationKind) String() string {
	return string(e)
}

func NewRecommendationKind(s string) RecommendationKind {
	switch s {
	case RecommendationKindComponentUpgrade.String():
		return RecommendationKindComponentUpgrade
	default:
		return RecommendationKindSystemicCVE
	}
}

var AllRecommendationKinds = []string{
	RecommendationKindSystemicCVE.String(),
	RecommendationKindComponentUpgrade.String(),
}

// RecommendationFixStatus states how confident we are that upgrading resolves the CVE, based on
// scan data for the candidate (newer) version.
type RecommendationFixStatus string

const (
	// FixStatusFixedInLatest: a newer version is scanned and does NOT carry the CVE — provable fix.
	FixStatusFixedInLatest RecommendationFixStatus = "fixed_in_latest"
	// FixStatusPresentInLatest: a newer version exists and is scanned but STILL carries the CVE.
	FixStatusPresentInLatest RecommendationFixStatus = "present_in_latest"
	// FixStatusUnscannedLatest: a newer version exists but has no scan data yet — advisory only.
	FixStatusUnscannedLatest RecommendationFixStatus = "unscanned_latest"
	// FixStatusNoNewer: no newer version is known for the shared image.
	FixStatusNoNewer RecommendationFixStatus = "no_newer"
)

func (e RecommendationFixStatus) String() string {
	return string(e)
}

// Recommendation is the flat, kind-tagged shell returned on the wire. Kind-specific fields are
// nullable and populated per kind.
type Recommendation struct {
	Id                    string
	Kind                  RecommendationKind
	Title                 string
	Description           string
	Action                string
	Score                 float64
	MaxSeverity           string
	Counts                IssueSeverityCounts
	AffectedServicesCount int64
	FixStatus             RecommendationFixStatus

	// SYSTEMIC_CVE
	IssueId         *int64
	CveName         *string
	AffectedRegions []string

	// shared by both kinds (the image the operator updates)
	ComponentId        *int64
	ComponentCCRN      *string
	SuggestedVersionId *int64
	SuggestedTag       *string

	// COMPONENT_UPGRADE (phase 2)
	CurrentVersionId          *int64
	CurrentTag                *string
	FixedVulnerabilitiesCount *int64
}

type RecommendationList struct {
	Recommendations []Recommendation
	TotalCount      int64
}

// ComponentUpgradeTarget describes, for a (component, issue) pair, whether a newer version exists
// and whether scan data proves it resolves the issue. Produced by the DB layer; the rule maps it
// to a RecommendationFixStatus.
type ComponentUpgradeTarget struct {
	LatestVersion      string // the shared image's highest available tag ("" if none known)
	CandidateVersionId *int64 // id of the scanned ComponentVersion for LatestVersion (nil = not scanned)
	Scanned            bool   // a ComponentVersion row for LatestVersion exists
	Clean              bool   // Scanned AND that version has no (non-deleted) link to the issue
}

// SystemicCVEAggregate is the raw aggregation produced by the DB layer for the systemic-CVE
// pattern, grouped by (issue, shared component). The rule layer turns it into a Recommendation.
type SystemicCVEAggregate struct {
	IssueId               int64
	CveName               string
	ComponentId           int64
	ComponentCCRN         string
	MaxSeverity           string
	AffectedServicesCount int64
	AffectedRegions       []string
	Counts                IssueSeverityCounts
}

type RecommendationFilter struct {
	Kind                    []*string
	ServiceCCRN             []*string
	SupportGroupCCRN        []*string
	Region                  []*string
	MinAffectedServices     *int64
	MinFixedVulnerabilities *int64
	Limit                   *int64
}
