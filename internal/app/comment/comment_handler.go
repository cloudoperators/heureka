// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package comment

import (
	"context"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/event"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
)

type commentHandler struct {
	common.BaseHandler[*entity.Comment, entity.CommentResult, *entity.CommentFilter]
}

func NewCommentHandler(hc common.HandlerContext) CommentHandler {
	return &commentHandler{
		BaseHandler: common.NewBaseHandler(
			hc,
			common.BaseConfig[*entity.Comment, entity.CommentResult, *entity.CommentFilter]{
				Op:           appErrors.Op("commentHandler"),
				Entity:       "Comments",
				CursorEntity: "CommentCursors",
				CountEntity:  "CommentCount",
				GetFn:        hc.DB.GetComments,
				CursorsFn:    hc.DB.GetAllCommentCursors,
				CountFn:      hc.DB.CountComments,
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
	return ch.Create(ctx, comment)
}
