// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package issue_match

import (
	"context"
	"fmt"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/event"
	"github.com/cloudoperators/heureka/internal/app/severity"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/cloudoperators/heureka/internal/openfga"
)

type issueMatchHandler struct {
	common.BaseHandler[*entity.IssueMatch, entity.IssueMatchResult, *entity.IssueMatchFilter]
	severityHandler severity.SeverityHandler
}

func NewIssueMatchHandler(
	hc common.HandlerContext,
	ss severity.SeverityHandler,
) IssueMatchHandler {
	imh := &issueMatchHandler{
		BaseHandler: common.NewBaseHandler(hc, common.BaseConfig[*entity.IssueMatch, entity.IssueMatchResult, *entity.IssueMatchFilter]{
			Op:              appErrors.Op("issueMatchHandler"),
			Entity:          "IssueMatches",
			CursorEntity:    "IssueMatchCursors",
			CountEntity:     "IssueMatchCount",
			GetFn:           hc.DB.GetIssueMatches,
			CursorsFn:       hc.DB.GetAllIssueMatchCursors,
			CountFn:         hc.DB.CountIssueMatches,
			Authz:           hc.Authz,
			AuthzObjectType: openfga.TypeComponentInstance,
			AuthzApplyFn: func(f *entity.IssueMatchFilter, ids []*int64) {
				f.ComponentInstanceId = common.CombineFilterWithAccessibleIds(f.ComponentInstanceId, ids)
			},
			ListEventFn: func(f *entity.IssueMatchFilter, o *entity.ListOptions, r *entity.List[entity.IssueMatchResult]) any {
				return &ListIssueMatchesEvent{Filter: f, Options: o, Results: r}
			},
			CreateFn:      hc.DB.CreateIssueMatch,
			CreateEventFn: func(im *entity.IssueMatch) event.Event { return &CreateIssueMatchEvent{IssueMatch: im} },
			UpdateFn:      hc.DB.UpdateIssueMatch,
			UpdateEventFn: func(im *entity.IssueMatch) event.Event { return &UpdateIssueMatchEvent{IssueMatch: im} },
			ConvertResult: func(imr entity.IssueMatchResult) *entity.IssueMatch { return imr.IssueMatch },
			DeleteFn:      hc.DB.DeleteIssueMatch,
			DeleteEventFn: func(id int64) event.Event { return &DeleteIssueMatchEvent{IssueMatchID: id} },
			Auditor:       hc.Auditor,

			CreateIdFilter: func(id int64) *entity.IssueMatchFilter { return &entity.IssueMatchFilter{Id: []*int64{&id}} },
		}),
		severityHandler: ss,
	}

	return imh
}

func (imh *issueMatchHandler) GetIssueMatch(
	ctx context.Context,
	issueMatchId int64,
) (*entity.IssueMatch, error) {
	op := appErrors.CallerOp()

	currentUserId, err := common.GetCurrentUserId(ctx, imh.DB())
	if err != nil {
		return nil, appErrors.InternalError(string(op), "IssueMatch", fmt.Sprint(issueMatchId), err)
	}

	hasPermission, err := imh.Authz().CheckPermission(openfga.RelationInput{
		UserType:   openfga.TypeUser,
		UserId:     openfga.UserId(fmt.Sprint(currentUserId)),
		Relation:   openfga.RelCanView,
		ObjectType: openfga.TypeIssueMatch,
		ObjectId:   openfga.ObjectId(fmt.Sprint(issueMatchId)),
	})
	if err != nil {
		return nil, appErrors.InternalError(string(op), "IssueMatch", fmt.Sprint(issueMatchId), err)
	}

	if !hasPermission {
		return nil, appErrors.PermissionDeniedError(string(op), "IssueMatch", fmt.Sprint(issueMatchId))
	}

	result, err := imh.ListIssueMatches(
		ctx,
		&entity.IssueMatchFilter{Id: []*int64{&issueMatchId}},
		entity.NewListOptions(),
	)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "IssueMatch", fmt.Sprint(issueMatchId), err)
	}

	if len(result.Elements) != 1 {
		return nil, appErrors.InternalError(string(op), "IssueMatch", fmt.Sprint(issueMatchId),
			fmt.Errorf("expected 1, got %d", len(result.Elements)))
	}

	imh.PushEvent(&GetIssueMatchEvent{
		IssueMatchID: issueMatchId,
		Result:       result.Elements[0].IssueMatch,
	})

	return result.Elements[0].IssueMatch, nil
}

func (imh *issueMatchHandler) ListIssueMatches(
	ctx context.Context,
	filter *entity.IssueMatchFilter,
	options *entity.ListOptions,
) (*entity.List[entity.IssueMatchResult], error) {
	return imh.List(ctx, filter, options)
}

func (imh *issueMatchHandler) CreateIssueMatch(
	ctx context.Context,
	issueMatch *entity.IssueMatch,
) (*entity.IssueMatch, error) {
	effectiveSeverity, err := imh.severityHandler.GetSeverity(
		ctx,
		&entity.SeverityFilter{IssueId: []*int64{&issueMatch.IssueId}},
	)
	if err != nil {
		return nil, appErrors.InternalError(string(appErrors.CallerOp()), "IssueMatch", "", fmt.Errorf("could not get severity"))
	}

	issueMatch.Severity = *effectiveSeverity

	return imh.Create(ctx, issueMatch)
}

func (imh *issueMatchHandler) UpdateIssueMatch(
	ctx context.Context,
	issueMatch *entity.IssueMatch,
) (*entity.IssueMatch, error) {
	return imh.Update(ctx, issueMatch)
}

func (imh *issueMatchHandler) DeleteIssueMatch(ctx context.Context, id int64) error {
	return imh.Delete(ctx, id)
}
