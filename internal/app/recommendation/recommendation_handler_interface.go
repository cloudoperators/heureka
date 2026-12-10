// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package recommendation

import (
	"context"

	"github.com/cloudoperators/heureka/internal/entity"
)

type RecommendationHandler interface {
	GetRecommendations(ctx context.Context, filter *entity.RecommendationFilter) (*entity.RecommendationList, error)
}
