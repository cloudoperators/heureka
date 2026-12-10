// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package recommendation

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudoperators/heureka/internal/database"
	"github.com/cloudoperators/heureka/internal/entity"
)

// systemicCVERule surfaces a CVE that is open across many services via a shared component/image.
// The actionable unit is the shared image: the operator updates it in their own zone.
type systemicCVERule struct{}

func (r systemicCVERule) Kind() entity.RecommendationKind {
	return entity.RecommendationKindSystemicCVE
}

func (r systemicCVERule) Detect(
	ctx context.Context,
	db database.Database,
	filter entity.RecommendationFilter,
) ([]entity.Recommendation, error) {
	aggs, err := db.GetSystemicCVERecommendations(ctx, filter)
	if err != nil {
		return nil, err
	}

	recs := make([]entity.Recommendation, 0, len(aggs))
	for _, a := range aggs {
		issueId := a.IssueId
		cve := a.CveName
		componentId := a.ComponentId
		componentCCRN := a.ComponentCCRN

		zones := "all zones"
		if len(a.AffectedRegions) > 0 {
			zones = strings.Join(a.AffectedRegions, ", ")
		}

		target, err := db.GetComponentUpgradeTarget(ctx, a.ComponentId, a.IssueId)
		if err != nil {
			return nil, err
		}

		status, action, suggestedTag, suggestedVersionID := resolveUpgrade(a, zones, target)

		recs = append(recs, entity.Recommendation{
			Id:   fmt.Sprintf("systemic_cve:%d:%d", a.IssueId, a.ComponentId),
			Kind: entity.RecommendationKindSystemicCVE,
			Title: fmt.Sprintf(
				"%s affects %d services via shared image %s",
				a.CveName, a.AffectedServicesCount, a.ComponentCCRN,
			),
			Description: fmt.Sprintf(
				"%s is open on %d distinct services that share image %s - a single image update resolves it everywhere.",
				a.CveName, a.AffectedServicesCount, a.ComponentCCRN,
			),
			Action:                action,
			Score:                 float64(a.AffectedServicesCount) * severityWeight[a.MaxSeverity],
			MaxSeverity:           a.MaxSeverity,
			Counts:                a.Counts,
			AffectedServicesCount: a.AffectedServicesCount,
			FixStatus:             status,
			IssueId:               &issueId,
			CveName:               &cve,
			ComponentId:           &componentId,
			ComponentCCRN:         &componentCCRN,
			AffectedRegions:       a.AffectedRegions,
			SuggestedVersionId:    suggestedVersionID,
			SuggestedTag:          suggestedTag,
		})
	}

	return recs, nil
}

// resolveUpgrade maps a (component, issue) upgrade target to a fix-confidence status, the action
// sentence the operator sees, and the suggested target version — never claiming a fix we can't prove.
func resolveUpgrade(
	a entity.SystemicCVEAggregate,
	zones string,
	t entity.ComponentUpgradeTarget,
) (entity.RecommendationFixStatus, string, *string, *int64) {
	switch {
	case t.LatestVersion == "":
		return entity.FixStatusNoNewer,
			fmt.Sprintf("%s affects shared image %s, but no newer version is available - no fixed release yet.", a.CveName, a.ComponentCCRN),
			nil, nil
	case !t.Scanned:
		tag := t.LatestVersion

		return entity.FixStatusUnscannedLatest,
			fmt.Sprintf("Update shared image %s in your zone(s): %s. Newer version %s is available (fix not yet confirmed - pending scan).", a.ComponentCCRN, zones, t.LatestVersion),
			&tag, nil
	case t.Clean:
		tag := t.LatestVersion

		return entity.FixStatusFixedInLatest,
			fmt.Sprintf("Upgrade shared image %s to %s in your zone(s): %s - confirmed to clear %s.", a.ComponentCCRN, t.LatestVersion, zones, a.CveName),
			&tag, t.CandidateVersionId
	default:
		tag := t.LatestVersion

		return entity.FixStatusPresentInLatest,
			fmt.Sprintf("A newer version %s of image %s exists but still ships %s - needs a different remediation.", t.LatestVersion, a.ComponentCCRN, a.CveName),
			&tag, t.CandidateVersionId
	}
}
