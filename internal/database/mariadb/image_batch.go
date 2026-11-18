// SPDX-FileCopyrightText: 2025 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package mariadb

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/cloudoperators/heureka/internal/database/querycounter"
	"github.com/cloudoperators/heureka/internal/entity"
	"github.com/sirupsen/logrus"
)

// GetVersionsByComponentIDs returns component versions grouped by component ID in a single query.
// This eliminates N+1 queries when loading versions for multiple images.
// The optional serviceCCRN filter restricts results to versions that have component instances
// associated with the specified services.
func (s *SqlDatabase) GetVersionsByComponentIDs(ctx context.Context, componentIDs []int64, serviceCCRN []*string) (map[int64][]entity.ComponentVersionResult, error) {
	l := logrus.WithFields(logrus.Fields{
		"event":        "database.GetVersionsByComponentIDs",
		"componentIDs": componentIDs,
	})

	if len(componentIDs) == 0 {
		return map[int64][]entity.ComponentVersionResult{}, nil
	}

	query := sq.Select(
		"CV.componentversion_id",
		"CV.componentversion_component_id",
		"CV.componentversion_version",
		"CV.componentversion_tag",
		"CV.componentversion_repository",
		"CV.componentversion_organization",
		"CV.componentversion_created_at",
		"CV.componentversion_created_by",
		"CV.componentversion_deleted_at",
		"CV.componentversion_updated_at",
		"CV.componentversion_updated_by",
		"CV.componentversion_end_of_life",
		"CV.componentversion_latest_version",
		"CV.componentversion_is_outdated",
	).
		From("ComponentVersion CV").
		Where(sq.Eq{"CV.componentversion_component_id": componentIDs}).
		Where("CV.componentversion_deleted_at IS NULL")

	if len(serviceCCRN) > 0 {
		nonNilCCRNs := make([]string, 0, len(serviceCCRN))
		for _, c := range serviceCCRN {
			if c != nil {
				nonNilCCRNs = append(nonNilCCRNs, *c)
			}
		}

		if len(nonNilCCRNs) > 0 {
			query = query.
				Join("ComponentInstance CI ON CV.componentversion_id = CI.componentinstance_component_version_id").
				Join("Service S ON CI.componentinstance_service_id = S.service_id").
				Where(sq.Eq{"S.service_ccrn": nonNilCCRNs}).
				Where("CI.componentinstance_deleted_at IS NULL").
				Where("S.service_deleted_at IS NULL")
		}
	}

	query = query.
		GroupBy("CV.componentversion_id").
		OrderBy("CV.componentversion_component_id", "CV.componentversion_version DESC")

	sqlStr, args, err := query.ToSql()
	if err != nil {
		l.WithError(err).Error("Error building GetVersionsByComponentIDs query")
		return nil, fmt.Errorf("GetVersionsByComponentIDs: failed to build query: %w", err)
	}

	l.WithField("query", sqlStr).Debug("Executing GetVersionsByComponentIDs")

	querycounter.Increment(ctx)

	rows, err := s.db.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		l.WithError(err).Error("Error executing GetVersionsByComponentIDs query")
		return nil, fmt.Errorf("GetVersionsByComponentIDs: error executing query: %w", err)
	}

	defer func() {
		if err := rows.Close(); err != nil {
			l.Warnf("error closing rows: %s", err)
		}
	}()

	result := make(map[int64][]entity.ComponentVersionResult)

	for rows.Next() {
		var row componentVersionWithComponentRow
		if err := rows.Scan(
			&row.ID,
			&row.ComponentID,
			&row.Version,
			&row.Tag,
			&row.Repository,
			&row.Organization,
			&row.CreatedAt,
			&row.CreatedBy,
			&row.DeletedAt,
			&row.UpdatedAt,
			&row.UpdatedBy,
			&row.EndOfLife,
			&row.LatestVersion,
			&row.IsOutdated,
		); err != nil {
			l.WithError(err).Error("Error scanning GetVersionsByComponentIDs row")
			return nil, fmt.Errorf("GetVersionsByComponentIDs: error scanning row: %w", err)
		}

		componentID := GetInt64Value(row.ComponentID)
		cv := row.asComponentVersion()
		cvr := entity.ComponentVersionResult{
			ComponentVersion: &cv,
		}
		result[componentID] = append(result[componentID], cvr)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetVersionsByComponentIDs: row iteration error: %w", err)
	}

	return result, nil
}

// GetIssueCountsByComponentIDs returns issue severity counts grouped by component ID in a single query.
// This eliminates N+1 queries when loading vulnerability counts for multiple images.
// The optional serviceCCRN filter restricts counts to the specified services.
func (s *SqlDatabase) GetIssueCountsByComponentIDs(ctx context.Context, componentIDs []int64, serviceCCRN []*string) (map[int64]entity.IssueSeverityCounts, error) {
	l := logrus.WithFields(logrus.Fields{
		"event":        "database.GetIssueCountsByComponentIDs",
		"componentIDs": componentIDs,
	})

	if len(componentIDs) == 0 {
		return map[int64]entity.IssueSeverityCounts{}, nil
	}

	query := sq.Select(
		"CVR.component_id",
		"SUM(CVR.critical_count) as critical_count",
		"SUM(CVR.high_count) as high_count",
		"SUM(CVR.medium_count) as medium_count",
		"SUM(CVR.low_count) as low_count",
		"SUM(CVR.none_count) as none_count",
	).
		From("mvSingleComponentByServiceVulnerabilityCounts CVR").
		Where(sq.Eq{"CVR.component_id": componentIDs})

	if len(serviceCCRN) > 0 {
		nonNilCCRNs := make([]string, 0, len(serviceCCRN))
		for _, c := range serviceCCRN {
			if c != nil {
				nonNilCCRNs = append(nonNilCCRNs, *c)
			}
		}

		if len(nonNilCCRNs) > 0 {
			query = query.
				Join("Service S ON CVR.service_id = S.service_id").
				Where(sq.Eq{"S.service_ccrn": nonNilCCRNs})
		}
	}

	query = query.GroupBy("CVR.component_id")

	sqlStr, args, err := query.ToSql()
	if err != nil {
		l.WithError(err).Error("Error building GetIssueCountsByComponentIDs query")
		return nil, fmt.Errorf("GetIssueCountsByComponentIDs: failed to build query: %w", err)
	}

	l.WithField("query", sqlStr).Debug("Executing GetIssueCountsByComponentIDs")

	querycounter.Increment(ctx)

	rows, err := s.db.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		l.WithError(err).Error("Error executing GetIssueCountsByComponentIDs query")
		return nil, fmt.Errorf("GetIssueCountsByComponentIDs: error executing query: %w", err)
	}

	defer func() {
		if err := rows.Close(); err != nil {
			l.Warnf("error closing rows: %s", err)
		}
	}()

	result := make(map[int64]entity.IssueSeverityCounts)

	for rows.Next() {
		var row issueCountWithComponentRow
		if err := rows.Scan(
			&row.ComponentID,
			&row.Critical,
			&row.High,
			&row.Medium,
			&row.Low,
			&row.None,
		); err != nil {
			l.WithError(err).Error("Error scanning GetIssueCountsByComponentIDs row")
			return nil, fmt.Errorf("GetIssueCountsByComponentIDs: error scanning row: %w", err)
		}

		isc := row.asIssueSeverityCounts()
		result[row.ComponentID] = isc
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetIssueCountsByComponentIDs: row iteration error: %w", err)
	}

	return result, nil
}

// componentVersionWithComponentRow is a scan target for the batch versions query.
type componentVersionWithComponentRow struct {
	ID            sql.NullInt64  `db:"componentversion_id"`
	ComponentID   sql.NullInt64  `db:"componentversion_component_id"`
	Version       sql.NullString `db:"componentversion_version"`
	Tag           sql.NullString `db:"componentversion_tag"`
	Repository    sql.NullString `db:"componentversion_repository"`
	Organization  sql.NullString `db:"componentversion_organization"`
	CreatedAt     sql.NullTime   `db:"componentversion_created_at"`
	CreatedBy     sql.NullInt64  `db:"componentversion_created_by"`
	DeletedAt     sql.NullTime   `db:"componentversion_deleted_at"`
	UpdatedAt     sql.NullTime   `db:"componentversion_updated_at"`
	UpdatedBy     sql.NullInt64  `db:"componentversion_updated_by"`
	EndOfLife     sql.NullBool   `db:"componentversion_end_of_life"`
	LatestVersion sql.NullString `db:"componentversion_latest_version"`
	IsOutdated    sql.NullBool   `db:"componentversion_is_outdated"`
}

func (r *componentVersionWithComponentRow) asComponentVersion() entity.ComponentVersion {
	var eol *bool
	if r.EndOfLife.Valid {
		eol = &r.EndOfLife.Bool
	}

	var latestVersion *string

	if r.LatestVersion.Valid {
		v := r.LatestVersion.String
		latestVersion = &v
	}

	var isOutdated *bool
	if r.IsOutdated.Valid {
		isOutdated = &r.IsOutdated.Bool
	}

	return entity.ComponentVersion{
		Metadata: entity.Metadata{
			CreatedAt: GetTimeValue(r.CreatedAt),
			CreatedBy: GetInt64Value(r.CreatedBy),
			DeletedAt: GetTimeValue(r.DeletedAt),
			UpdatedAt: GetTimeValue(r.UpdatedAt),
			UpdatedBy: GetInt64Value(r.UpdatedBy),
		},
		Id:            GetInt64Value(r.ID),
		ComponentId:   GetInt64Value(r.ComponentID),
		Version:       GetStringValue(r.Version),
		Tag:           GetStringValue(r.Tag),
		Repository:    GetStringValue(r.Repository),
		Organization:  GetStringValue(r.Organization),
		EndOfLife:     eol,
		LatestVersion: latestVersion,
		IsOutdated:    isOutdated,
	}
}

// issueCountWithComponentRow is a scan target for the batch issue counts query.
type issueCountWithComponentRow struct {
	ComponentID int64         `db:"component_id"`
	Critical    sql.NullInt64 `db:"critical_count"`
	High        sql.NullInt64 `db:"high_count"`
	Medium      sql.NullInt64 `db:"medium_count"`
	Low         sql.NullInt64 `db:"low_count"`
	None        sql.NullInt64 `db:"none_count"`
}

func (r *issueCountWithComponentRow) asIssueSeverityCounts() entity.IssueSeverityCounts {
	isc := entity.IssueSeverityCounts{
		Critical: GetInt64Value(r.Critical),
		High:     GetInt64Value(r.High),
		Medium:   GetInt64Value(r.Medium),
		Low:      GetInt64Value(r.Low),
		None:     GetInt64Value(r.None),
	}
	isc.Total = isc.Critical + isc.High + isc.Medium + isc.Low + isc.None

	return isc
}

// GetVulnerabilitiesByComponentIDs returns active vulnerabilities grouped by component ID.
// When serviceCCRN is provided, the returned severity reflects any active rescore remediations
// scoped to those services (via mvVulnerabilityService), falling back to the global
// mvVulnerabilityList severity when no service-specific rescore exists.
func (s *SqlDatabase) GetVulnerabilitiesByComponentIDs(ctx context.Context, componentIDs []int64, serviceCCRN []*string) (map[int64][]entity.VulnerabilityResult, error) {
	l := logrus.WithFields(logrus.Fields{
		"event":        "database.GetVulnerabilitiesByComponentIDs",
		"componentIDs": componentIDs,
	})

	if len(componentIDs) == 0 {
		return map[int64][]entity.VulnerabilityResult{}, nil
	}

	nonNilCCRNs := make([]string, 0, len(serviceCCRN))
	for _, c := range serviceCCRN {
		if c != nil {
			nonNilCCRNs = append(nonNilCCRNs, *c)
		}
	}

	severityExpr := "MVL.max_severity"
	if len(nonNilCCRNs) > 0 {
		severityExpr = `COALESCE(
			ELT(
				MAX(FIELD(MVS.max_severity, 'None', 'Low', 'Medium', 'High', 'Critical')),
				'None', 'Low', 'Medium', 'High', 'Critical'
			),
			MVL.max_severity
		)`
	}

	query := sq.Select(
		"CV.componentversion_component_id",
		"I.issue_id",
		"I.issue_primary_name",
		"I.issue_description",
		"I.issue_known_exploited",
		"I.issue_known_exploited_added_date",
		"I.issue_known_exploited_due_date",
		"I.issue_epss_score",
		"I.issue_epss_percentile",
	).
		Column(fmt.Sprintf("%s AS effective_severity", severityExpr)).
		Column("MVL.earliest_remediation_date").
		Column("MVL.source_url").
		From("ComponentVersionIssue CVI").
		Join("ComponentVersion CV ON CVI.componentversionissue_component_version_id = CV.componentversion_id").
		Join("Issue I ON CVI.componentversionissue_issue_id = I.issue_id").
		Join("mvVulnerabilityList MVL ON I.issue_id = MVL.issue_id")

	if len(nonNilCCRNs) > 0 {
		inPlaceholders := strings.TrimSuffix(strings.Repeat("?,", len(nonNilCCRNs)), ",")

		ccrnArgs := make([]interface{}, 0, len(nonNilCCRNs))
		for _, c := range nonNilCCRNs {
			ccrnArgs = append(ccrnArgs, c)
		}

		query = query.
			LeftJoin(fmt.Sprintf(
				"mvVulnerabilityService MVS ON MVS.issue_id = I.issue_id AND MVS.service_id IN (SELECT service_id FROM Service WHERE service_ccrn IN (%s) AND service_deleted_at IS NULL)",
				inPlaceholders,
			), ccrnArgs...)
	}

	query = query.
		Where(sq.Eq{"CV.componentversion_component_id": componentIDs}).
		Where("CVI.componentversionissue_deleted_at IS NULL").
		Where("CV.componentversion_deleted_at IS NULL").
		Where("I.issue_deleted_at IS NULL").
		GroupBy("CV.componentversion_component_id", "I.issue_id").
		OrderBy(
			"CV.componentversion_component_id",
			fmt.Sprintf("FIELD(%s, 'Critical','High','Medium','Low','None') ASC", severityExpr),
			"I.issue_primary_name ASC",
		)

	sqlStr, args, err := query.ToSql()
	if err != nil {
		l.WithError(err).Error("Error building GetVulnerabilitiesByComponentIDs query")
		return nil, fmt.Errorf("GetVulnerabilitiesByComponentIDs: failed to build query: %w", err)
	}

	l.WithField("query", sqlStr).Debug("Executing GetVulnerabilitiesByComponentIDs")

	querycounter.Increment(ctx)

	rows, err := s.db.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		l.WithError(err).Error("Error executing GetVulnerabilitiesByComponentIDs query")
		return nil, fmt.Errorf("GetVulnerabilitiesByComponentIDs: error executing query: %w", err)
	}

	defer func() {
		if err := rows.Close(); err != nil {
			l.Warnf("error closing rows: %s", err)
		}
	}()

	result := make(map[int64][]entity.VulnerabilityResult)

	for rows.Next() {
		var componentID sql.NullInt64

		var issueID sql.NullInt64

		var primaryName sql.NullString

		var description sql.NullString

		var severity sql.NullString

		var remediationDate sql.NullTime

		var sourceURL sql.NullString

		var knownExploited sql.NullBool

		var kevAddedDate sql.NullTime

		var kevDueDate sql.NullTime

		var epssScore sql.NullFloat64

		var epssPercentile sql.NullFloat64

		if err := rows.Scan(
			&componentID,
			&issueID,
			&primaryName,
			&description,
			&knownExploited,
			&kevAddedDate,
			&kevDueDate,
			&epssScore,
			&epssPercentile,
			&severity,
			&remediationDate,
			&sourceURL,
		); err != nil {
			l.WithError(err).Error("Error scanning GetVulnerabilitiesByComponentIDs row")
			return nil, fmt.Errorf("GetVulnerabilitiesByComponentIDs: error scanning row: %w", err)
		}

		if !componentID.Valid || !issueID.Valid {
			continue
		}

		vr := entity.VulnerabilityResult{
			IssueID:        issueID.Int64,
			PrimaryName:    GetStringValue(primaryName),
			Description:    GetStringValue(description),
			MaxSeverity:    GetStringValue(severity),
			KnownExploited: knownExploited.Bool && knownExploited.Valid,
		}
		if remediationDate.Valid {
			vr.EarliestRemediationDate = &remediationDate.Time
		}

		if sourceURL.Valid {
			vr.SourceURL = sourceURL.String
		}

		if kevAddedDate.Valid {
			vr.KnownExploitedAddedDate = &kevAddedDate.Time
		}

		if kevDueDate.Valid {
			vr.KnownExploitedDueDate = &kevDueDate.Time
		}

		if epssScore.Valid {
			vr.EpssScore = &epssScore.Float64
		}

		if epssPercentile.Valid {
			vr.EpssPercentile = &epssPercentile.Float64
		}

		result[componentID.Int64] = append(result[componentID.Int64], vr)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetVulnerabilitiesByComponentIDs: row iteration error: %w", err)
	}

	return result, nil
}

// GetVulnerabilityCountsByComponentIDs returns the total count of active vulnerabilities
// per component ID using the mvVulnerabilityList materialized view.
func (s *SqlDatabase) GetVulnerabilityCountsByComponentIDs(ctx context.Context, componentIDs []int64) (map[int64]int, error) {
	l := logrus.WithFields(logrus.Fields{
		"event":        "database.GetVulnerabilityCountsByComponentIDs",
		"componentIDs": componentIDs,
	})

	if len(componentIDs) == 0 {
		return map[int64]int{}, nil
	}

	query := sq.Select(
		"CV.componentversion_component_id",
		"COUNT(DISTINCT CVI.componentversionissue_issue_id) as vuln_count",
	).
		From("ComponentVersionIssue CVI").
		Join("ComponentVersion CV ON CVI.componentversionissue_component_version_id = CV.componentversion_id").
		Join("mvVulnerabilityList MVL ON CVI.componentversionissue_issue_id = MVL.issue_id").
		Where(sq.Eq{"CV.componentversion_component_id": componentIDs}).
		Where("CVI.componentversionissue_deleted_at IS NULL").
		Where("CV.componentversion_deleted_at IS NULL").
		GroupBy("CV.componentversion_component_id")

	sqlStr, args, err := query.ToSql()
	if err != nil {
		l.WithError(err).Error("Error building GetVulnerabilityCountsByComponentIDs query")
		return nil, fmt.Errorf("GetVulnerabilityCountsByComponentIDs: failed to build query: %w", err)
	}

	l.WithField("query", sqlStr).Debug("Executing GetVulnerabilityCountsByComponentIDs")

	querycounter.Increment(ctx)

	rows, err := s.db.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		l.WithError(err).Error("Error executing GetVulnerabilityCountsByComponentIDs query")
		return nil, fmt.Errorf("GetVulnerabilityCountsByComponentIDs: error executing query: %w", err)
	}

	defer func() {
		if err := rows.Close(); err != nil {
			l.Warnf("error closing rows: %s", err)
		}
	}()

	result := make(map[int64]int)

	for rows.Next() {
		var componentID sql.NullInt64

		var count sql.NullInt64

		if err := rows.Scan(&componentID, &count); err != nil {
			l.WithError(err).Error("Error scanning GetVulnerabilityCountsByComponentIDs row")
			return nil, fmt.Errorf("GetVulnerabilityCountsByComponentIDs: error scanning row: %w", err)
		}

		if componentID.Valid {
			result[componentID.Int64] = int(GetInt64Value(count))
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetVulnerabilityCountsByComponentIDs: row iteration error: %w", err)
	}

	return result, nil
}
