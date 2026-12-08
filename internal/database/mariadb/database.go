// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package mariadb

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/cloudoperators/heureka/internal/database/querycounter"
	"github.com/cloudoperators/heureka/internal/entity"
	"github.com/cloudoperators/heureka/internal/util"
	_ "github.com/go-sql-driver/mysql"
	"github.com/sirupsen/logrus"
)

const (
	FILTER_FORMAT_STR = " %s %s"
	OP_AND            = "AND"
	OP_OR             = "OR"

	ERROR_MSG_PREPARED_STMT = "Error while creating prepared statement."
)

type SqlDatabase struct {
	db                    Db
	defaultIssuePriority  int64
	defaultRepositoryName string
	dbName                string

	scannerRunAcc *scannerRunAccess
}

func (s *SqlDatabase) CloseConnection() error {
	return s.db.Close()
}

func NewSqlDatabase(cfg util.Config) (*SqlDatabase, error) {
	db, err := NewDb(cfg)
	if err != nil {
		return nil, err
	}

	_, _ = db.Exec(fmt.Sprintf("USE %s", cfg.DBName))

	return &SqlDatabase{
		db:                    db,
		defaultIssuePriority:  cfg.DefaultIssuePriority,
		defaultRepositoryName: cfg.DefaultRepositoryName,
		dbName:                cfg.DBName,
		scannerRunAcc:         newScannerRunAccess(),
	}, nil
}

func (s *SqlDatabase) GetDb() Db {
	return s.db
}

func (s *SqlDatabase) DropSchema(name string) error {
	_, err := s.db.Exec(fmt.Sprintf("DROP SCHEMA IF EXISTS %s", name))
	return err
}

func (s *SqlDatabase) ConnectDB(dbName string) error {
	s.dbName = dbName
	return s.connectDB()
}

func (s *SqlDatabase) connectDB() error {
	_, err := s.db.Exec(fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s ; USE %s", s.dbName, s.dbName))
	if err != nil {
		return fmt.Errorf("could not use database '%s'. %w", s.dbName, err)
	}

	return nil
}

func (s *SqlDatabase) GrantAccess(username string, database string, host string) error {
	_, err := s.db.Exec(fmt.Sprintf("GRANT ALL ON %s TO '%s'@'%s';", database, username, host))
	if err != nil {
		return err
	}

	_, err = s.db.Exec(fmt.Sprintf("GRANT ALL ON %s.* TO '%s'@'%s';", database, username, host))

	return err
}

// GetDefaultIssuePriority ...
func (s *SqlDatabase) GetDefaultIssuePriority() int64 {
	return s.defaultIssuePriority
}

func (s *SqlDatabase) GetDefaultRepositoryName() string {
	return s.defaultRepositoryName
}

func combineFilterQueries(filterQueries []string, op string) string {
	filterStr := ""
	i := 0

	for _, f := range filterQueries {
		if f == "" {
			continue
		}

		if i > 0 {
			filterStr = fmt.Sprintf(FILTER_FORMAT_STR, filterStr, op)
		}

		filterStr = fmt.Sprintf(FILTER_FORMAT_STR, filterStr, f)
		i += 1
	}

	// encapsulate in brackets
	if filterStr != "" {
		filterStr = fmt.Sprintf("( %s )", filterStr)
	}

	return filterStr
}

func buildFilterQuery[T any](filter []T, expr string, op string) string {
	filterStr := ""

	for i := range filter {
		if i > 0 {
			filterStr = fmt.Sprintf(FILTER_FORMAT_STR, filterStr, op)
		}

		filterStr = fmt.Sprintf(FILTER_FORMAT_STR, filterStr, expr)
	}

	// encapsulate in brackets
	if filterStr != "" {
		filterStr = fmt.Sprintf("( %s )", filterStr)
	}

	return filterStr
}

func buildQueryParameters[T any](params []any, filter []T) []any {
	return buildQueryParametersCount(params, filter, 1)
}

func buildQueryParametersCount[T any](params []any, filter []T, count int) []any {
	for _, item := range filter {
		for range count {
			params = append(params, item)
		}
	}

	return params
}

func performInsert[T any](s *SqlDatabase, query string, item T, l *logrus.Entry) (int64, error) {
	res, err := performExec(s.db, query, item, l)
	if err != nil {
		return -1, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		msg := "Error while getting last insert id"
		l.WithFields(
			logrus.Fields{
				"error": err,
			},
		).Error(msg)

		return -1, fmt.Errorf("%s", msg)
	}

	l.WithFields(
		logrus.Fields{
			"id": id,
		},
	).Debug("Successfully performed insert")

	return id, nil
}

func performExec[T any](db Db, query string, item T, l *logrus.Entry) (sql.Result, error) {
	stmt, err := db.PrepareNamed(query)
	if err != nil {
		msg := ERROR_MSG_PREPARED_STMT
		l.WithFields(
			logrus.Fields{
				"error": err,
				"query": query,
			},
		).Error(msg)

		return nil, fmt.Errorf("%s", msg)
	}

	defer func() {
		if err := stmt.Close(); err != nil {
			logrus.Warnf("error during close stmt: %s", err)
		}
	}()

	res, err := stmt.Exec(item)
	if err != nil {
		l.WithFields(
			logrus.Fields{
				"error": err,
			},
		).Error(err.Error())

		return nil, err
	}

	return res, nil
}

func performListScan[T DatabaseRow, E entity.HeurekaEntity | DatabaseRow | string](
	ctx context.Context,
	stmt Stmt,
	filterParameters []any,
	l *logrus.Entry,
	listBuilder func([]E, T) []E,
) ([]E, error) {
	querycounter.Increment(ctx)

	rows, err := stmt.QueryxContext(ctx, filterParameters...)
	if err != nil {
		msg := "Error while performing Query from prepared Statement"
		l.WithFields(
			logrus.Fields{
				"error":      err.Error(),
				"parameters": filterParameters,
			},
		).Error(msg)

		return nil, fmt.Errorf("%s", msg)
	}

	defer func() {
		if err := rows.Close(); err != nil {
			logrus.Warnf("error during close rows: %s", err)
		}
	}()

	var listEntries []E

	for rows.Next() {
		var row T

		err := rows.StructScan(&row)
		if err != nil {
			msg := "Error while scanning struct"
			cols, _ := rows.Columns()
			l.WithFields(
				logrus.Fields{
					"error":           err.Error(),
					"returnedColumns": cols,
				},
			).Error(msg)

			return nil, fmt.Errorf("%s", msg)
		}

		listEntries = listBuilder(listEntries, row)
	}

	if err := rows.Err(); err != nil {
		msg := "Error while iterating over result rows"
		l.WithFields(
			logrus.Fields{
				"error":      err.Error(),
				"parameters": filterParameters,
			},
		).Error(msg)

		return nil, fmt.Errorf("%s", msg)
	}

	l.WithFields(
		logrus.Fields{
			"count": len(listEntries),
		},
	).Debug("Successfully performed list scan")

	return listEntries, nil
}

func performIdScan(ctx context.Context, stmt Stmt, filterParameters []any, l *logrus.Entry) ([]int64, error) {
	querycounter.Increment(ctx)

	rows, err := stmt.QueryxContext(ctx, filterParameters...)
	if err != nil {
		msg := "Error while performing query with prepared Statement"
		l.WithFields(
			logrus.Fields{
				"error":             err,
				"preparedStatement": stmt,
				"parameters":        filterParameters,
			},
		).Error(msg)

		return make([]int64, 0), fmt.Errorf("%s", msg)
	}

	defer func() {
		if err := rows.Close(); err != nil {
			logrus.Warnf("error during close rows: %s", err)
		}
	}()

	var listEntries []int64

	for rows.Next() {
		var row int64

		err = rows.Scan(&row)
		if err != nil {
			msg := "Error while scanning into in64"
			cols, _ := rows.Columns()
			l.WithFields(
				logrus.Fields{
					"error":           err,
					"returnedColumns": cols,
				},
			).Error(msg)

			return make([]int64, 0), fmt.Errorf("%s", msg)
		}

		listEntries = append(listEntries, row)
	}

	l.WithFields(
		logrus.Fields{
			"id_count": len(listEntries),
		},
	).Debug("Successfully performed id scan")

	return listEntries, nil
}

func performCountScan(ctx context.Context, stmt Stmt, filterParameters []any, l *logrus.Entry) (int64, error) {
	querycounter.Increment(ctx)

	rows, err := stmt.QueryxContext(ctx, filterParameters...)
	if err != nil {
		msg := "Error while performing query with prepared Statement"
		l.WithFields(
			logrus.Fields{
				"error":             err,
				"preparedStatement": stmt,
				"parameters":        filterParameters,
			},
		).Error(msg)

		return -1, fmt.Errorf("%s", msg)
	}

	defer func() {
		if err := rows.Close(); err != nil {
			logrus.Warnf("error during close rows: %s", err)
		}
	}()

	rows.Next()

	var row int64

	err = rows.Scan(&row)
	if err != nil {
		msg := "Error while scanning into in64"
		cols, _ := rows.Columns()
		l.WithFields(
			logrus.Fields{
				"error":           err,
				"returnedColumns": cols,
			},
		).Error(msg)

		return -1, fmt.Errorf("%s", msg)
	}

	l.WithFields(
		logrus.Fields{
			"count": row,
		},
	).Debug("Successfully performed count scan")

	return row, nil
}

func GetDefaultOrder(
	order []entity.Order,
	by entity.OrderByField,
	direction entity.OrderDirection,
) []entity.Order {
	if len(order) == 0 {
		order = append([]entity.Order{{By: by, Direction: direction}}, order...)
	}

	return order
}

func buildStateFilterQuery(state []entity.StateFilterType, prefix string) string {
	stateQueries := []string{}
	if len(state) < 1 {
		stateQueries = append(stateQueries, fmt.Sprintf("%s_deleted_at IS NULL", prefix))
	} else {
		for i := range state {
			switch state[i] {
			case entity.Active:
				stateQueries = append(stateQueries, fmt.Sprintf("%s_deleted_at IS NULL", prefix))
			case entity.Deleted:
				stateQueries = append(
					stateQueries,
					fmt.Sprintf("%s_deleted_at IS NOT NULL", prefix),
				)
			}
		}
	}

	return combineFilterQueries(stateQueries, OP_OR)
}

func buildTimeRangeFilterQuery(filter []any, column string) string {
	if len(filter) == 0 || filter[0] == nil {
		return ""
	}

	tf, ok := filter[0].(*entity.TimeFilter)
	if !ok || tf == nil {
		return ""
	}

	var parts []string

	if !tf.After.IsZero() {
		parts = append(parts, fmt.Sprintf("%s >= ?", column))
	}

	if !tf.Before.IsZero() {
		parts = append(parts, fmt.Sprintf("%s <= ?", column))
	}

	return strings.Join(parts, " AND ")
}

func NewTimeRangeFilterProperty[T any](column string, param func(T) *entity.TimeFilter) *FilterProperty[T] {
	return &FilterProperty[T]{
		BuildQuery: func(filter []any) string { return buildTimeRangeFilterQuery(filter, column) },
		GetParam: func(f T) []any {
			tf := param(f)
			if tf == nil {
				return nil
			}

			return []any{tf}
		},
		BuildParams: func(f T) []any {
			tf := param(f)
			if tf == nil {
				return nil
			}

			var params []any

			if !tf.After.IsZero() {
				params = append(params, tf.After)
			}

			if !tf.Before.IsZero() {
				params = append(params, tf.Before)
			}

			return params
		},
	}
}

// validateJsonFilterAttrs returns an error if any JSON key is not a valid JSONPath identifier.
func validateJsonFilterAttrs(j *entity.Json) ([]util.JsonAttribute, error) {
	attrs := util.SeparateJsonAttributes(*j)
	for _, a := range attrs {
		if !util.IsValidJsonPathKey(a.Key) {
			return nil, fmt.Errorf("invalid JSON filter key %q", a.Key)
		}
	}

	return attrs, nil
}

func buildJsonFilterQuery(filter []*entity.Json, column string, op string) string {
	var conFilQueries []string

	for _, conFil := range filter {
		attrs, err := validateJsonFilterAttrs(conFil)
		if err != nil {
			logrus.WithError(err).Warning("Skipping JSON filter entry with invalid key")
			continue
		}

		var queries []string
		for _, conAttr := range attrs {
			queries = append(
				queries,
				fmt.Sprintf("JSON_VALUE(%s, '$.%s') = ?", column, conAttr.Key),
			)
		}

		if len(queries) > 0 {
			conFilQueries = append(conFilQueries, combineFilterQueries(queries, OP_AND))
		}
	}

	return combineFilterQueries(conFilQueries, op)
}

func buildJsonQueryParameters(params []any, filter []*entity.Json) []any {
	var conQueryParams []any

	for _, conFil := range filter {
		attrs, err := validateJsonFilterAttrs(conFil)
		if err != nil {
			continue
		}

		for _, conAttr := range attrs {
			conQueryParams = append(conQueryParams, conAttr.Attr)
		}
	}

	return buildQueryParameters(params, conQueryParams)
}
