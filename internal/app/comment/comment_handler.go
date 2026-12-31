// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package comment

import (
	"context"
	"fmt"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/event"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/cloudoperators/heureka/internal/openfga"
)

type commentHandler struct {
	common.BaseHandler[*entity.Comment, entity.CommentResult, *entity.CommentFilter]
}

func NewCommentHandler(hc common.HandlerContext) CommentHandler {
	return &commentHandler{
		BaseHandler: common.NewBaseHandler(
			hc,
			common.BaseConfig[*entity.Comment, entity.CommentResult, *entity.CommentFilter]{
				Op:              appErrors.Op("commentHandler"),
				Entity:          "Comments",
				CursorEntity:    "CommentCursors",
				CountEntity:     "CommentCount",
				GetFn:           hc.DB.GetComments,
				CursorsFn:       hc.DB.GetAllCommentCursors,
				CountFn:         hc.DB.CountComments,
				Authz:           hc.Authz,
				AuthzObjectType: openfga.TypeIssueMatch,
				AuthzApplyFn: func(f *entity.CommentFilter, ids []*int64) {
					f.IssueMatchId = common.CombineFilterWithAccessibleIds(f.IssueMatchId, ids)
				},
				ListEventFn: func(f *entity.CommentFilter, o *entity.ListOptions, r *entity.List[entity.CommentResult]) any {
					return &ListCommentsEvent{Filter: f, Options: o, Results: r}
				},
				CreateFn:      hc.DB.CreateComment,
				CreateEventFn: func(c *entity.Comment) event.Event { return &CreateCommentEvent{Comment: c} },
				Auditor:       hc.Auditor,
			},
		),
	}
}

func (ch *commentHandler) ListComments(
	ctx context.Context, filter *entity.CommentFilter, options *entity.ListOptions,
) (*entity.List[entity.CommentResult], error) {
	return ch.List(ctx, filter, options)
}

func (ch *commentHandler) CreateComment(
	ctx context.Context, comment *entity.Comment,
) (*entity.Comment, error) {
	op := appErrors.CallerOp()

	if comment == nil {
		return nil, appErrors.E(op, "Comment", appErrors.InvalidArgument, "comment cannot be nil")
	}

	if err := ch.checkWritePermission(ctx, op, comment.IssueMatchId); err != nil {
		return nil, err
	}

	return ch.Create(ctx, comment)
}

// checkWritePermission verifies that the current user has can_write on the parent IssueMatch.
func (ch *commentHandler) checkWritePermission(ctx context.Context, op appErrors.Op, issueMatchId int64) error {
	if ch.Authz() == nil {
		return appErrors.InternalError(string(op), "Comment", "", fmt.Errorf("authorization is not configured"))
	}

	currentUserId, err := common.GetCurrentUserId(ctx, ch.DB())
	if err != nil {
		return appErrors.InternalError(string(op), "Comment", "", err)
	}

	hasPermission, err := ch.Authz().CheckPermission(openfga.RelationInput{
		UserType:   openfga.TypeUser,
		UserId:     openfga.UserIdFromInt(currentUserId),
		Relation:   openfga.RelCanWrite,
		ObjectType: openfga.TypeIssueMatch,
		ObjectId:   openfga.ObjectIdFromInt(issueMatchId),
	})
	if err != nil {
		return appErrors.InternalError(string(op), "Comment", "", err)
	}

	if !hasPermission {
		return appErrors.PermissionDeniedError(string(op), "IssueMatch", fmt.Sprint(issueMatchId))
	}

	return nil
}
