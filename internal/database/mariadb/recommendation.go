// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package mariadb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/cloudoperators/heureka/internal/entity"
	"github.com/sirupsen/logrus"
)

const (
	defaultMinAffectedServices = 5
	defaultRecommendationLimit = 20
)

func derefStringSlice(ss []*string) []string {
	out := make([]string, 0, len(ss))
	for _, s := range ss {
		if s != nil {
			out = append(out, *s)
		}
	}

	return out
}

// GetSystemicCVERecommendations detects CVEs that are open across many distinct services via a
// shared component (base image). Grouped by (issue, shared component) so each row is a single
// actionable unit: update that image. Computed live over IssueMatch (NOT the junction MVs, which
// omit the per-(service,issue) status gate and would overcount affected services), applying the
// status/type/deleted gates and remediation suppression at row level.
func (s *SqlDatabase) GetSystemicCVERecommendations(
	ctx context.Context,
	filter entity.RecommendationFilter,
) ([]entity.SystemicCVEAggregate, error) {
	l := logrus.WithFields(logrus.Fields{
		"event": "database.GetSystemicCVERecommendations",
	})

	minAffected := int64(defaultMinAffectedServices)
	if filter.MinAffectedServices != nil && *filter.MinAffectedServices > 0 {
		minAffected = *filter.MinAffectedServices
	}

	limit := uint64(defaultRecommendationLimit)
	if filter.Limit != nil && *filter.Limit > 0 {
		limit = uint64(*filter.Limit)
	}

	effectiveRating := effectiveRatingCol("IM.issuematch_rating")
	rescoreJoinExpr, rescoreJoinArgs := latestRescoreJoin("CI.componentinstance_service_id", "IM.issuematch_issue_id")

	svc := "CI.componentinstance_service_id"

	q := sq.Select(
		"I.issue_id AS issue_id",
		"I.issue_primary_name AS cve",
		"CV.componentversion_component_id AS component_id",
		"C.component_ccrn AS component_ccrn",
		fmt.Sprintf(`ELT(
			MAX(FIELD(%s, 'None', 'Low', 'Medium', 'High', 'Critical')),
			'None', 'Low', 'Medium', 'High', 'Critical'
		) AS max_severity`, effectiveRating),
		fmt.Sprintf("COUNT(DISTINCT %s) AS affected_services", svc),
		"GROUP_CONCAT(DISTINCT CI.componentinstance_region) AS affected_regions",
		fmt.Sprintf("COUNT(DISTINCT CASE WHEN %s = 'Critical' THEN %s END) AS critical_count", effectiveRating, svc),
		fmt.Sprintf("COUNT(DISTINCT CASE WHEN %s = 'High' THEN %s END) AS high_count", effectiveRating, svc),
		fmt.Sprintf("COUNT(DISTINCT CASE WHEN %s = 'Medium' THEN %s END) AS medium_count", effectiveRating, svc),
		fmt.Sprintf("COUNT(DISTINCT CASE WHEN %s = 'Low' THEN %s END) AS low_count", effectiveRating, svc),
		fmt.Sprintf("COUNT(DISTINCT CASE WHEN %s = 'None' THEN %s END) AS none_count", effectiveRating, svc),
		fmt.Sprintf("COUNT(DISTINCT %s) AS total_count", svc),
	).
		From("IssueMatch IM").
		Join("ComponentInstance CI ON CI.componentinstance_id = IM.issuematch_component_instance_id AND CI.componentinstance_deleted_at IS NULL").
		Join("ComponentVersion CV ON CV.componentversion_id = CI.componentinstance_component_version_id AND CV.componentversion_deleted_at IS NULL").
		Join("Component C ON C.component_id = CV.componentversion_component_id AND C.component_deleted_at IS NULL").
		Join("Issue I ON I.issue_id = IM.issuematch_issue_id AND I.issue_deleted_at IS NULL").
		LeftJoin(rescoreJoinExpr, rescoreJoinArgs...).
		Where("IM.issuematch_status = ?", "new").
		Where("IM.issuematch_deleted_at IS NULL").
		Where("I.issue_type = ?", "Vulnerability").
		Where(`NOT EXISTS (
			SELECT 1 FROM Remediation R
			WHERE R.remediation_issue_id = IM.issuematch_issue_id
			  AND R.remediation_service_id = CI.componentinstance_service_id
			  AND R.remediation_deleted_at IS NULL
			  AND (R.remediation_expiration_date IS NULL OR R.remediation_expiration_date >= CURDATE())
		)`).
		GroupBy("I.issue_id", "I.issue_primary_name", "CV.componentversion_component_id", "C.component_ccrn").
		Having(fmt.Sprintf("COUNT(DISTINCT %s) >= ?", svc), minAffected).
		OrderBy("affected_services DESC").
		Limit(limit)

	if regions := derefStringSlice(filter.Region); len(regions) > 0 {
		q = q.Where(sq.Eq{"CI.componentinstance_region": regions})
	}

	if ccrns := derefStringSlice(filter.ServiceCCRN); len(ccrns) > 0 {
		q = q.
			Join("Service S ON S.service_id = CI.componentinstance_service_id AND S.service_deleted_at IS NULL").
			Where(sq.Eq{"S.service_ccrn": ccrns})
	}

	if sgccrns := derefStringSlice(filter.SupportGroupCCRN); len(sgccrns) > 0 {
		placeholders := strings.Repeat("?,", len(sgccrns))
		placeholders = "(" + placeholders[:len(placeholders)-1] + ")"
		sgArgs := buildQueryParameters([]any{}, sgccrns)
		q = q.Where(
			sq.Expr(
				fmt.Sprintf(`EXISTS (
					SELECT 1
					FROM SupportGroupService SGS
					INNER JOIN SupportGroup SG
						ON SG.supportgroup_id = SGS.supportgroupservice_support_group_id
						AND SG.supportgroup_deleted_at IS NULL
					WHERE SGS.supportgroupservice_service_id = CI.componentinstance_service_id
					  AND SGS.supportgroupservice_deleted_at IS NULL
					  AND SG.supportgroup_ccrn IN %s
				)`, placeholders),
				sgArgs...,
			),
		)
	}

	rawSQL, args, err := q.ToSql()
	if err != nil {
		l.WithField("error", err).Error("failed to build GetSystemicCVERecommendations query")

		return nil, err
	}

	stmt, err := s.db.PreparexContext(ctx, rawSQL)
	if err != nil {
		l.WithFields(logrus.Fields{"error": err, "query": rawSQL}).Error(ERROR_MSG_PREPARED_STMT)

		return nil, fmt.Errorf("%s", ERROR_MSG_PREPARED_STMT)
	}

	defer func() {
		if err := stmt.Close(); err != nil {
			logrus.Warnf("error during close stmt: %s", err)
		}
	}()

	return performListScan(
		ctx,
		stmt,
		args,
		l,
		func(l []entity.SystemicCVEAggregate, e SystemicCVEAggregateRow) []entity.SystemicCVEAggregate {
			return append(l, e.AsSystemicCVEAggregate())
		},
	)
}

// GetComponentUpgradeTarget reports, for a (component, issue) pair, whether a newer version of the
// shared image exists and whether scan data proves it resolves the issue. "Clean" is decided by an
// anti-join on ComponentVersionIssue (the table the Keppel scanner links a version's CVEs into) —
// NOT IssueMatch, because a candidate (non-deployed) version has no component instances.
func (s *SqlDatabase) GetComponentUpgradeTarget(
	ctx context.Context,
	componentId int64,
	issueId int64,
) (entity.ComponentUpgradeTarget, error) {
	l := logrus.WithFields(logrus.Fields{"event": "database.GetComponentUpgradeTarget"})

	var target entity.ComponentUpgradeTarget

	// 1) The shared image's highest available tag. issue-1306 writes the same latest_version to every
	// row of a component, so MAX just selects that single value.
	latestSQL, latestArgs, err := sq.Select("MAX(cv.componentversion_latest_version) AS latest").
		From("ComponentVersion cv").
		Where(sq.Eq{"cv.componentversion_component_id": componentId}).
		Where("cv.componentversion_deleted_at IS NULL").
		Where("cv.componentversion_latest_version IS NOT NULL").
		Where("cv.componentversion_latest_version != ''").
		ToSql()
	if err != nil {
		return target, err
	}

	var latest sql.NullString
	if err := s.db.Get(&latest, latestSQL, latestArgs...); err != nil && !errors.Is(err, sql.ErrNoRows) {
		l.WithField("error", err).Error("failed to query latest_version")

		return target, err
	}

	if !latest.Valid || latest.String == "" {
		return target, nil // no newer version known -> FixStatusNoNewer
	}

	target.LatestVersion = latest.String

	// 2) A scanned ComponentVersion for that latest tag, and whether it is clean of the issue.
	type candidateRow struct {
		Id    sql.NullInt64 `db:"id"`
		Clean int64         `db:"clean"`
	}

	candSQL, candArgs, err := sq.Select("cv.componentversion_id AS id").
		Column(`NOT EXISTS (
			SELECT 1 FROM ComponentVersionIssue cvi
			WHERE cvi.componentversionissue_component_version_id = cv.componentversion_id
			  AND cvi.componentversionissue_issue_id = ?
			  AND cvi.componentversionissue_deleted_at IS NULL
		) AS clean`, issueId).
		From("ComponentVersion cv").
		Where(sq.Eq{"cv.componentversion_component_id": componentId}).
		Where("cv.componentversion_deleted_at IS NULL").
		Where(sq.Or{
			sq.Eq{"cv.componentversion_tag": target.LatestVersion},
			sq.Eq{"cv.componentversion_version": target.LatestVersion},
		}).
		OrderBy("cv.componentversion_id DESC").
		Limit(1).
		ToSql()
	if err != nil {
		return target, err
	}

	var cand candidateRow
	if err := s.db.Get(&cand, candSQL, candArgs...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return target, nil // newer version exists but is not scanned -> FixStatusUnscannedLatest
		}

		l.WithField("error", err).Error("failed to query candidate component version")

		return target, err
	}

	target.Scanned = true

	if cand.Id.Valid {
		id := cand.Id.Int64
		target.CandidateVersionId = &id
	}

	target.Clean = cand.Clean == 1

	return target, nil
}
