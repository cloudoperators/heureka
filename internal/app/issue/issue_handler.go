// SPDX-FileCopyrightText: 2025 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package issue

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/event"
	applog "github.com/cloudoperators/heureka/internal/app/logging"
	"github.com/cloudoperators/heureka/internal/cache"
	"github.com/cloudoperators/heureka/internal/database"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/sirupsen/logrus"
)

type issueHandler struct {
	common.BaseHandler[*entity.Issue, entity.IssueResult, *entity.IssueFilter]
}

func NewIssueHandler(hc common.HandlerContext) IssueHandler {
	return &issueHandler{
		BaseHandler: common.NewBaseHandler(hc, common.BaseConfig[*entity.Issue, entity.IssueResult, *entity.IssueFilter]{
			Op:        appErrors.Op("issueHandler"),
			Entity:    "Issues",
			GetFn:     hc.DB.GetIssues,
			CursorsFn: hc.DB.GetAllIssueCursors,

			CreateFn:      hc.DB.CreateIssue,
			CreateEventFn: func(i *entity.Issue) event.Event { return &CreateIssueEvent{Issue: i} },
			UpdateFn:      hc.DB.UpdateIssue,
			UpdateEventFn: func(i *entity.Issue) event.Event { return &UpdateIssueEvent{Issue: i} },
			ConvertResult: func(ir entity.IssueResult) *entity.Issue { return ir.Issue },
			DeleteFn:      hc.DB.DeleteIssue,
			DeleteEventFn: func(id int64) event.Event { return &DeleteIssueEvent{IssueID: id} },
			Auditor:       hc.Auditor,

			CreateIdFilter: func(id int64) *entity.IssueFilter { return &entity.IssueFilter{Id: []*int64{&id}} },
		}),
	}
}

func (is *issueHandler) GetIssue(ctx context.Context, id int64) (*entity.Issue, error) {
	op := appErrors.CallerOp()

	if id <= 0 {
		return nil, appErrors.E(op, "Issue", appErrors.InvalidArgument, fmt.Sprintf("invalid ID: %d", id))
	}

	lo := entity.IssueListOptions{ListOptions: *entity.NewListOptions()}

	issues, err := is.ListIssues(ctx, &entity.IssueFilter{Id: []*int64{&id}}, &lo)
	if err != nil {
		return nil, appErrors.E(op, "Issue", strconv.FormatInt(id, 10), appErrors.Internal, err)
	}

	if len(issues.Elements) == 0 {
		return nil, appErrors.E(op, "Issue", strconv.FormatInt(id, 10), appErrors.NotFound)
	}

	if len(issues.Elements) > 1 {
		return nil, appErrors.E(op, "Issue", strconv.FormatInt(id, 10), appErrors.Internal,
			fmt.Sprintf("found %d issues with ID %d, expected 1", len(issues.Elements), id))
	}

	issue := issues.Elements[0].Issue
	is.PushEvent(&GetIssueEvent{IssueID: id, Issue: issue})

	return issue, nil
}

func (is *issueHandler) ListIssues(
	ctx context.Context,
	filter *entity.IssueFilter,
	options *entity.IssueListOptions,
) (*entity.IssueList, error) {
	op := appErrors.CallerOp()

	issueList := entity.IssueList{List: &entity.List[entity.IssueResult]{}}

	common.EnsurePaginated(&filter.Paginated)

	options = ensureIssueListOptions(options)

	if options.IncludeAggregations {
		res, err := cache.CallCached[[]entity.IssueResult](
			is.Cache(),
			cache.NewCacheCallParams(
				common.DefaultCacheTTL, ctx, "GetIssuesWithAggregations",
				is.DB().GetIssuesWithAggregations, filter, options.Order,
			),
		)
		if err != nil {
			wrappedErr := appErrors.InternalError(string(op), "Issues", "", err)
			applog.LogError(logrus.StandardLogger(), wrappedErr, logrus.Fields{"filter": filter})

			return nil, wrappedErr
		}

		issueList.Elements = res
	} else {
		res, err := cache.CallCached[[]entity.IssueResult](
			is.Cache(),
			cache.NewCacheCallParams(
				common.DefaultCacheTTL, ctx, "GetIssues",
				is.DB().GetIssues, filter, options.Order,
			),
		)
		if err != nil {
			wrappedErr := appErrors.InternalError(string(op), "Issues", "", err)
			applog.LogError(logrus.StandardLogger(), wrappedErr, logrus.Fields{"filter": filter})

			return nil, wrappedErr
		}

		issueList.Elements = res
	}

	if options.ShowPageInfo && len(issueList.Elements) > 0 {
		cursors, err := cache.CallCached[[]string](
			is.Cache(),
			cache.NewCacheCallParams(
				common.DefaultCacheTTL, ctx, "GetAllIssueCursors",
				is.DB().GetAllIssueCursors, filter, options.Order,
			),
		)
		if err != nil {
			wrappedErr := appErrors.InternalError(string(op), "IssueCursors", "", err)
			applog.LogError(logrus.StandardLogger(), wrappedErr, logrus.Fields{"filter": filter})

			return nil, wrappedErr
		}

		issueList.PageInfo = common.GetPageInfo(issueList.Elements, cursors, *filter.First, filter.After)
	}

	if options.ShowPageInfo || options.ShowTotalCount || options.ShowIssueTypeCounts {
		counts, err := cache.CallCached[*entity.IssueTypeCounts](
			is.Cache(),
			cache.NewCacheCallParams(
				common.DefaultCacheTTL, ctx, "CountIssueTypes",
				is.DB().CountIssueTypes, filter,
			),
		)
		if err != nil {
			wrappedErr := appErrors.InternalError(string(op), "IssueTypeCounts", "", err)
			applog.LogError(logrus.StandardLogger(), wrappedErr, logrus.Fields{"filter": filter})

			return nil, wrappedErr
		}

		tc := counts.TotalIssueCount()
		issueList.PolicyViolationCount = &counts.PolicyViolationCount
		issueList.SecurityEventCount = &counts.SecurityEventCount
		issueList.VulnerabilityCount = &counts.VulnerabilityCount
		issueList.TotalCount = &tc
	}

	is.PushEvent(&ListIssuesEvent{Filter: filter, Options: options, Issues: &issueList})

	return &issueList, nil
}

func (is *issueHandler) CreateIssue(ctx context.Context, issue *entity.Issue) (*entity.Issue, error) {
	return is.Create(ctx, issue)
}

func (is *issueHandler) UpdateIssue(ctx context.Context, issue *entity.Issue) (*entity.Issue, error) {
	return is.Update(ctx, issue)
}

func (is *issueHandler) DeleteIssue(ctx context.Context, id int64) error {
	return is.Delete(ctx, id)
}

func (is *issueHandler) AddComponentVersionToIssue(
	ctx context.Context,
	issueId, componentVersionId int64,
) (*entity.Issue, error) {
	op := appErrors.CallerOp()

	if err := is.DB().AddComponentVersionToIssue(issueId, componentVersionId); err != nil {
		duplicateEntryError := &database.DuplicateEntryDatabaseError{}
		if errors.As(err, &duplicateEntryError) {
			return nil, appErrors.AlreadyExistsError(string(op), "ComponentVersionIssue",
				fmt.Sprintf("issue:%d-componentVersion:%d", issueId, componentVersionId))
		}

		return nil, appErrors.InternalError(string(op), "ComponentVersionIssue",
			fmt.Sprintf("issue:%d-componentVersion:%d", issueId, componentVersionId), err)
	}

	is.PushEvent(&AddComponentVersionToIssueEvent{
		IssueID:            issueId,
		ComponentVersionID: componentVersionId,
	})

	return is.GetIssue(ctx, issueId)
}

func (is *issueHandler) RemoveComponentVersionFromIssue(
	ctx context.Context,
	issueId, componentVersionId int64,
) (*entity.Issue, error) {
	op := appErrors.CallerOp()

	if err := is.DB().RemoveComponentVersionFromIssue(issueId, componentVersionId); err != nil {
		return nil, appErrors.InternalError(string(op), "ComponentVersionIssue",
			fmt.Sprintf("issue:%d-componentVersion:%d", issueId, componentVersionId), err)
	}

	is.PushEvent(&RemoveComponentVersionFromIssueEvent{
		IssueID:            issueId,
		ComponentVersionID: componentVersionId,
	})

	return is.GetIssue(ctx, issueId)
}

func (is *issueHandler) ListIssueNames(
	ctx context.Context,
	filter *entity.IssueFilter,
	options *entity.ListOptions,
) ([]string, error) {
	op := appErrors.CallerOp()

	issueNames, err := cache.CallCached[[]string](
		is.Cache(),
		cache.NewCacheCallParams(
			common.DefaultCacheTTL, ctx, "GetIssueNames",
			is.DB().GetIssueNames, filter,
		),
	)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "IssueNames", "", err)
	}

	is.PushEvent(&ListIssueNamesEvent{Filter: filter, Options: options, Names: issueNames})

	return issueNames, nil
}

func (is *issueHandler) GetIssueSeverityCounts(
	ctx context.Context,
	filter *entity.IssueFilter,
) (*entity.IssueSeverityCounts, error) {
	op := appErrors.CallerOp()

	counts, err := cache.CallCached[*entity.IssueSeverityCounts](
		is.Cache(),
		cache.NewCacheCallParams(
			common.DefaultCacheTTL, ctx, "CountIssueRatings",
			is.DB().CountIssueRatings, filter,
		),
	)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "IssueSeverityCounts", "", err)
	}

	is.PushEvent(&GetIssueSeverityCountsEvent{Filter: filter, Counts: counts})

	return counts, nil
}

func (is *issueHandler) GetIssueTrend(
	ctx context.Context,
	filter *entity.IssueTrendFilter,
) (*entity.IssueTrend, error) {
	op := appErrors.CallerOp()

	if filter == nil {
		filter = &entity.IssueTrendFilter{}
	}

	trend, err := is.DB().GetIssueTrend(ctx, *filter)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "IssueTrend", "", err)
	}

	return trend, nil
}

func ensureIssueListOptions(options *entity.IssueListOptions) *entity.IssueListOptions {
	if options == nil {
		return &entity.IssueListOptions{
			ListOptions: *common.EnsureListOptions(nil),
		}
	}

	return options
}
