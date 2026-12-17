// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package baseResolver

import (
	"context"
	"strconv"

	"github.com/cloudoperators/heureka/internal/api/graphql/graph/model"
	"github.com/cloudoperators/heureka/internal/app"
	"github.com/cloudoperators/heureka/internal/entity"
	"github.com/sirupsen/logrus"
)

func recommendationKindToEntity(k model.RecommendationKind) string {
	switch k {
	case model.RecommendationKindComponentUpgrade:
		return entity.RecommendationKindComponentUpgrade.String()
	default:
		return entity.RecommendationKindSystemicCVE.String()
	}
}

func recommendationKindToModel(k entity.RecommendationKind) model.RecommendationKind {
	switch k {
	case entity.RecommendationKindComponentUpgrade:
		return model.RecommendationKindComponentUpgrade
	default:
		return model.RecommendationKindSystemicCve
	}
}

func recommendationFixStatusToModel(s entity.RecommendationFixStatus) model.RecommendationFixStatus {
	switch s {
	case entity.FixStatusFixedInLatest:
		return model.RecommendationFixStatusFixedInLatest
	case entity.FixStatusPresentInLatest:
		return model.RecommendationFixStatusPresentInLatest
	case entity.FixStatusUnscannedLatest:
		return model.RecommendationFixStatusUnscannedLatest
	default:
		return model.RecommendationFixStatusNoNewer
	}
}

func int64PtrToIDPtr(v *int64) *string {
	if v == nil {
		return nil
	}

	s := strconv.FormatInt(*v, 10)

	return &s
}

func int64PtrToIntPtr(v *int64) *int {
	if v == nil {
		return nil
	}

	i := int(*v)

	return &i
}

func RecommendationBaseResolver(
	app app.Heureka,
	ctx context.Context,
	filter *model.RecommendationFilter,
) (*model.RecommendationList, error) {
	logrus.WithField("filter", filter).Debug("Called RecommendationBaseResolver")

	entityFilter := &entity.RecommendationFilter{}

	if filter != nil {
		for _, k := range filter.Kind {
			s := recommendationKindToEntity(k)
			entityFilter.Kind = append(entityFilter.Kind, &s)
		}

		entityFilter.ServiceCCRN = strSliceToPtrSlice(filter.ServiceCcrn)
		entityFilter.SupportGroupCCRN = strSliceToPtrSlice(filter.SupportGroupCcrn)
		entityFilter.Region = strSliceToPtrSlice(filter.Region)

		if filter.MinAffectedServices != nil {
			v := int64(*filter.MinAffectedServices)
			entityFilter.MinAffectedServices = &v
		}

		if filter.MinFixedVulnerabilities != nil {
			v := int64(*filter.MinFixedVulnerabilities)
			entityFilter.MinFixedVulnerabilities = &v
		}

		if filter.Limit != nil {
			v := int64(*filter.Limit)
			entityFilter.Limit = &v
		}
	}

	list, err := app.GetRecommendations(ctx, entityFilter)
	if err != nil {
		return nil, ToGraphQLError(err)
	}

	recommendations := make([]*model.Recommendation, len(list.Recommendations))
	for i := range list.Recommendations {
		r := list.Recommendations[i]
		recommendations[i] = &model.Recommendation{
			ID:                        r.Id,
			Kind:                      recommendationKindToModel(r.Kind),
			Title:                     r.Title,
			Description:               r.Description,
			Action:                    r.Action,
			Score:                     r.Score,
			MaxSeverity:               model.SeverityValues(r.MaxSeverity),
			Counts:                    severityCountsToModel(r.Counts),
			AffectedServicesCount:     int(r.AffectedServicesCount),
			FixStatus:                 recommendationFixStatusToModel(r.FixStatus),
			ComponentID:               int64PtrToIDPtr(r.ComponentId),
			ComponentCcrn:             r.ComponentCCRN,
			SuggestedVersionID:        int64PtrToIDPtr(r.SuggestedVersionId),
			SuggestedTag:              r.SuggestedTag,
			IssueID:                   int64PtrToIDPtr(r.IssueId),
			CveName:                   r.CveName,
			AffectedRegions:           r.AffectedRegions,
			CurrentVersionID:          int64PtrToIDPtr(r.CurrentVersionId),
			CurrentTag:                r.CurrentTag,
			FixedVulnerabilitiesCount: int64PtrToIntPtr(r.FixedVulnerabilitiesCount),
		}
	}

	return &model.RecommendationList{
		Recommendations: recommendations,
		TotalCount:      int(list.TotalCount),
	}, nil
}

func severityCountsToModel(c entity.IssueSeverityCounts) *model.SeverityCounts {
	return &model.SeverityCounts{
		Critical: int(c.Critical),
		High:     int(c.High),
		Medium:   int(c.Medium),
		Low:      int(c.Low),
		None:     int(c.None),
		Total:    int(c.Total),
	}
}
