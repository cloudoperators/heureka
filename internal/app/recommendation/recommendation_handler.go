// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package recommendation

import (
	"context"
	"sort"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/database"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
)

type recommendationHandler struct {
	db    database.Database
	rules []RecommendationRule
}

func NewRecommendationHandler(hc common.HandlerContext) RecommendationHandler {
	return &recommendationHandler{
		db: hc.DB,
		rules: []RecommendationRule{
			systemicCVERule{},
		},
	}
}

func kindSet(kinds []*string) map[entity.RecommendationKind]bool {
	if len(kinds) == 0 {
		return nil
	}

	m := make(map[entity.RecommendationKind]bool, len(kinds))
	for _, k := range kinds {
		if k != nil {
			m[entity.NewRecommendationKind(*k)] = true
		}
	}

	return m
}

func (h *recommendationHandler) GetRecommendations(
	ctx context.Context,
	filter *entity.RecommendationFilter,
) (*entity.RecommendationList, error) {
	op := appErrors.CallerOp()

	if filter == nil {
		filter = &entity.RecommendationFilter{}
	}

	selected := kindSet(filter.Kind)

	var all []entity.Recommendation

	for _, rule := range h.rules {
		if selected != nil && !selected[rule.Kind()] {
			continue
		}

		recs, err := rule.Detect(ctx, h.db, *filter)
		if err != nil {
			return nil, appErrors.InternalError(string(op), "Recommendation", "", err)
		}

		all = append(all, recs...)
	}

	// Single prioritized worklist across all kinds.
	sort.SliceStable(all, func(i, j int) bool {
		return all[i].Score > all[j].Score
	})

	total := int64(len(all))

	if filter.Limit != nil && *filter.Limit > 0 && int(*filter.Limit) < len(all) {
		all = all[:*filter.Limit]
	}

	return &entity.RecommendationList{Recommendations: all, TotalCount: total}, nil
}
