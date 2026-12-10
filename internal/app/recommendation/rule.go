// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package recommendation

import (
	"context"

	"github.com/cloudoperators/heureka/internal/database"
	"github.com/cloudoperators/heureka/internal/entity"
)

// RecommendationRule detects one kind of recommendation. New patterns plug in by implementing this
// interface and adding the rule to the handler's registry — no API or handler change required.
type RecommendationRule interface {
	Kind() entity.RecommendationKind
	Detect(ctx context.Context, db database.Database, filter entity.RecommendationFilter) ([]entity.Recommendation, error)
}

// severityWeight ranks recommendations by blast radius, weighted by severity.
var severityWeight = map[string]float64{
	"Critical": 8,
	"High":     4,
	"Medium":   2,
	"Low":      1,
	"None":     0,
}
