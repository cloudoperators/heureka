// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package openfga

import (
	"context"
	"fmt"

	"github.com/cloudoperators/heureka/internal/database"
	"github.com/cloudoperators/heureka/internal/entity"
	"github.com/sirupsen/logrus"
)

const (
	backfillPageSize   = 1000
	backfillWriteBatch = 100
)

// RunTupleBackfill is called at startup. And queries every existing database entity and writes any missing
// OpenFGA tuples into the FGA Server with idempotentency. AddRelationBulk in writeBatched silently ignores existing tuples.

func RunTupleBackfill(ctx context.Context, db database.Database, authz Authorization) error {
	if authz == nil {
		return nil
	}

	l := logrus.WithField("component", "openfga_backfill")
	l.Info("Starting OpenFGA tuple backfill")

	steps := []struct {
		name string
		fn   func() error
	}{
		{"services", func() error {
			return backfillWithSystemRole(ctx, db, authz, TypeService, fetchServicePage)
		}},
		{"support_groups", func() error {
			return backfillWithSystemRole(ctx, db, authz, TypeSupportGroup, fetchSupportGroupPage)
		}},
		{"components", func() error {
			return backfillWithSystemRole(ctx, db, authz, TypeComponent, fetchComponentPage)
		}},
		{"issues", func() error {
			return backfillWithSystemRole(ctx, db, authz, TypeIssue, fetchIssuePage)
		}},
		{"issue_repositories", func() error {
			return backfillWithSystemRole(ctx, db, authz, TypeIssueRepository, fetchIssueRepositoryPage)
		}},
		{"component_versions", func() error { return backfillComponentVersions(ctx, db, authz) }},
		{"component_instances", func() error { return backfillComponentInstances(ctx, db, authz) }},
		{"issue_matches", func() error { return backfillIssueMatches(ctx, db, authz) }},
		{"issue_variants", func() error { return backfillIssueVariants(ctx, db, authz) }},
	}

	for _, step := range steps {
		if err := step.fn(); err != nil {
			return fmt.Errorf("openfga backfill %s: %w", step.name, err)
		}
		l.WithField("entity", step.name).Info("backfill step complete")
	}

	l.Info("OpenFGA tuple backfill complete")
	return nil
}

// writeBatched writes tuples to OpenFGA in chunks of backfillWriteBatch (the OpenFGA API limit).
func writeBatched(authz Authorization, tuples []RelationInput) error {
	for i := 0; i < len(tuples); i += backfillWriteBatch {
		end := i + backfillWriteBatch
		if end > len(tuples) {
			end = len(tuples)
		}
		if err := authz.AddRelationBulk(tuples[i:end]); err != nil {
			return err
		}
	}
	return nil
}

func systemRoleTuple(objectType ObjectType, objectId int64) RelationInput {
	return RelationInput{
		UserType:   TypeRole,
		UserId:     UserId(SystemRoleId),
		Relation:   RelRole,
		ObjectType: objectType,
		ObjectId:   ObjectIdFromInt(objectId),
	}
}

// pageFetcher returns (ids, lastCursor, error) for one page of entities.
// When the returned slice is shorter than pageSize, the caller stops iterating.
type pageFetcher func(ctx context.Context, db database.Database, pageSize int, after *string) (ids []int64, lastCursor string, err error)

// backfillWithSystemRole pages through all entities of objectType and writes one
// (role:system_role -[role]-> objectType:id) tuple per entity.
func backfillWithSystemRole(
	ctx context.Context,
	db database.Database,
	authz Authorization,
	objectType ObjectType,
	fetch pageFetcher,
) error {
	pageSize := backfillPageSize
	var after *string

	for {
		ids, lastCursor, err := fetch(ctx, db, pageSize, after)
		if err != nil {
			return err
		}

		tuples := make([]RelationInput, 0, len(ids))
		for _, id := range ids {
			tuples = append(tuples, systemRoleTuple(objectType, id))
		}

		if err := writeBatched(authz, tuples); err != nil {
			return err
		}

		if len(ids) < pageSize {
			break
		}
		after = &lastCursor
	}
	return nil
}

// --- Page fetchers for simple (system-role-only) entity types ---

func fetchServicePage(ctx context.Context, db database.Database, pageSize int, after *string) ([]int64, string, error) {
	results, err := db.GetServices(ctx, &entity.ServiceFilter{
		Paginated: entity.Paginated{First: &pageSize, After: after},
	}, nil)
	if err != nil {
		return nil, "", err
	}
	ids := make([]int64, 0, len(results))
	var lastCursor string
	for _, r := range results {
		ids = append(ids, r.Id)
		lastCursor = r.WithCursor.Value
	}
	return ids, lastCursor, nil
}

func fetchSupportGroupPage(ctx context.Context, db database.Database, pageSize int, after *string) ([]int64, string, error) {
	results, err := db.GetSupportGroups(ctx, &entity.SupportGroupFilter{
		Paginated: entity.Paginated{First: &pageSize, After: after},
	}, nil)
	if err != nil {
		return nil, "", err
	}
	ids := make([]int64, 0, len(results))
	var lastCursor string
	for _, r := range results {
		ids = append(ids, r.Id)
		lastCursor = r.WithCursor.Value
	}
	return ids, lastCursor, nil
}

func fetchComponentPage(ctx context.Context, db database.Database, pageSize int, after *string) ([]int64, string, error) {
	results, err := db.GetComponents(ctx, &entity.ComponentFilter{
		Paginated: entity.Paginated{First: &pageSize, After: after},
	}, nil)
	if err != nil {
		return nil, "", err
	}
	ids := make([]int64, 0, len(results))
	var lastCursor string
	for _, r := range results {
		ids = append(ids, r.Id)
		lastCursor = r.WithCursor.Value
	}
	return ids, lastCursor, nil
}

func fetchIssuePage(ctx context.Context, db database.Database, pageSize int, after *string) ([]int64, string, error) {
	results, err := db.GetIssues(ctx, &entity.IssueFilter{
		Paginated: entity.Paginated{First: &pageSize, After: after},
	}, nil)
	if err != nil {
		return nil, "", err
	}
	ids := make([]int64, 0, len(results))
	var lastCursor string
	for _, r := range results {
		// r.Issue.Id rather than r.Id — IssueResult embeds both *Issue and *IssueVariant
		ids = append(ids, r.Issue.Id)
		lastCursor = r.WithCursor.Value
	}
	return ids, lastCursor, nil
}

func fetchIssueRepositoryPage(ctx context.Context, db database.Database, pageSize int, after *string) ([]int64, string, error) {
	results, err := db.GetIssueRepositories(ctx, &entity.IssueRepositoryFilter{
		Paginated: entity.Paginated{First: &pageSize, After: after},
	}, nil)
	if err != nil {
		return nil, "", err
	}
	ids := make([]int64, 0, len(results))
	var lastCursor string
	for _, r := range results {
		ids = append(ids, r.Id)
		lastCursor = r.WithCursor.Value
	}
	return ids, lastCursor, nil
}

// --- Complex backfillers (entities with parent-link tuples) ---

func backfillComponentVersions(ctx context.Context, db database.Database, authz Authorization) error {
	pageSize := backfillPageSize
	var after *string

	for {
		results, err := db.GetComponentVersions(ctx, &entity.ComponentVersionFilter{
			Paginated: entity.Paginated{First: &pageSize, After: after},
		}, nil)
		if err != nil {
			return err
		}

		tuples := make([]RelationInput, 0, len(results)*2)
		for _, r := range results {
			tuples = append(tuples, systemRoleTuple(TypeComponentVersion, r.Id))
			if r.ComponentId != 0 {
				tuples = append(tuples, RelationInput{
					UserType:   TypeComponentVersion,
					UserId:     UserIdFromInt(r.Id),
					Relation:   RelComponentVersion,
					ObjectType: TypeComponent,
					ObjectId:   ObjectIdFromInt(r.ComponentId),
				})
			}
		}

		if err := writeBatched(authz, tuples); err != nil {
			return err
		}

		if len(results) < pageSize {
			break
		}
		cursor := results[len(results)-1].WithCursor.Value
		after = &cursor
	}
	return nil
}

func backfillComponentInstances(ctx context.Context, db database.Database, authz Authorization) error {
	pageSize := backfillPageSize
	var after *string

	for {
		results, err := db.GetComponentInstances(ctx, &entity.ComponentInstanceFilter{
			Paginated: entity.Paginated{First: &pageSize, After: after},
		}, nil)
		if err != nil {
			return err
		}

		// 3 tuples per instance: system-role, related_service, component_instance->component_version
		tuples := make([]RelationInput, 0, len(results)*3)
		for _, r := range results {
			tuples = append(tuples, systemRoleTuple(TypeComponentInstance, r.Id))
			if r.ServiceId != 0 {
				tuples = append(tuples, RelationInput{
					UserType:   TypeService,
					UserId:     UserIdFromInt(r.ServiceId),
					Relation:   RelRelatedService,
					ObjectType: TypeComponentInstance,
					ObjectId:   ObjectIdFromInt(r.Id),
				})
			}
			if r.ComponentVersionId != 0 {
				tuples = append(tuples, RelationInput{
					UserType:   TypeComponentInstance,
					UserId:     UserIdFromInt(r.Id),
					Relation:   RelComponentInstance,
					ObjectType: TypeComponentVersion,
					ObjectId:   ObjectIdFromInt(r.ComponentVersionId),
				})
			}
		}

		if err := writeBatched(authz, tuples); err != nil {
			return err
		}

		if len(results) < pageSize {
			break
		}
		cursor := results[len(results)-1].WithCursor.Value
		after = &cursor
	}
	return nil
}

func backfillIssueMatches(ctx context.Context, db database.Database, authz Authorization) error {
	pageSize := backfillPageSize
	var after *string

	for {
		results, err := db.GetIssueMatches(ctx, &entity.IssueMatchFilter{
			Paginated: entity.Paginated{First: &pageSize, After: after},
		}, nil)
		if err != nil {
			return err
		}

		// 2 tuples per match: system-role, component_instance->issue_match
		tuples := make([]RelationInput, 0, len(results)*2)
		for _, r := range results {
			tuples = append(tuples, systemRoleTuple(TypeIssueMatch, r.Id))
			if r.ComponentInstanceId != 0 {
				tuples = append(tuples, RelationInput{
					UserType:   TypeComponentInstance,
					UserId:     UserIdFromInt(r.ComponentInstanceId),
					Relation:   RelComponentInstance,
					ObjectType: TypeIssueMatch,
					ObjectId:   ObjectIdFromInt(r.Id),
				})
			}
		}

		if err := writeBatched(authz, tuples); err != nil {
			return err
		}

		if len(results) < pageSize {
			break
		}
		cursor := results[len(results)-1].WithCursor.Value
		after = &cursor
	}
	return nil
}

func backfillIssueVariants(ctx context.Context, db database.Database, authz Authorization) error {
	pageSize := backfillPageSize
	var after *string

	for {
		results, err := db.GetIssueVariants(ctx, &entity.IssueVariantFilter{
			Paginated: entity.Paginated{First: &pageSize, After: after},
		}, nil)
		if err != nil {
			return err
		}

		// 2 tuples per variant: system-role, issue_repository->issue_variant
		tuples := make([]RelationInput, 0, len(results)*2)
		for _, r := range results {
			tuples = append(tuples, systemRoleTuple(TypeIssueVariant, r.Id))
			if r.IssueRepositoryId != 0 {
				tuples = append(tuples, RelationInput{
					UserType:   TypeIssueRepository,
					UserId:     UserIdFromInt(r.IssueRepositoryId),
					Relation:   RelIssueRepository,
					ObjectType: TypeIssueVariant,
					ObjectId:   ObjectIdFromInt(r.Id),
				})
			}
		}

		if err := writeBatched(authz, tuples); err != nil {
			return err
		}

		if len(results) < pageSize {
			break
		}
		cursor := results[len(results)-1].WithCursor.Value
		after = &cursor
	}
	return nil
}
