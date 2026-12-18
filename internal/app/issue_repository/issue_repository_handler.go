// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package issue_repository

import (
	"context"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/event"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
)

type issueRepositoryHandler struct {
	common.BaseHandler[*entity.IssueRepository, entity.IssueRepositoryResult, *entity.IssueRepositoryFilter]
}

func NewIssueRepositoryHandler(hc common.HandlerContext) IssueRepositoryHandler {
	return &issueRepositoryHandler{
		BaseHandler: common.NewBaseHandler(hc, common.BaseConfig[*entity.IssueRepository, entity.IssueRepositoryResult, *entity.IssueRepositoryFilter]{
			Op:           appErrors.Op("issueRepositoryHandler"),
			Entity:       "IssueRepositories",
			CursorEntity: "IssueRepositoryCursors",
			CountEntity:  "IssueRepositoryCount",
			GetFn:        hc.DB.GetIssueRepositories,
			CursorsFn:    hc.DB.GetAllIssueRepositoryCursors,
			CountFn:      hc.DB.CountIssueRepositories,
			ListEventFn: func(f *entity.IssueRepositoryFilter, o *entity.ListOptions, r *entity.List[entity.IssueRepositoryResult]) any {
				return &ListIssueRepositoriesEvent{Filter: f, Options: o, Results: r}
			},
			CreateFn:      hc.DB.CreateIssueRepository,
			CreateEventFn: func(ir *entity.IssueRepository) event.Event { return &CreateIssueRepositoryEvent{IssueRepository: ir} },
			UpdateFn:      hc.DB.UpdateIssueRepository,
			UpdateEventFn: func(ir *entity.IssueRepository) event.Event { return &UpdateIssueRepositoryEvent{IssueRepository: ir} },
			ConvertResult: func(irr entity.IssueRepositoryResult) *entity.IssueRepository { return irr.IssueRepository },
			DeleteFn:      hc.DB.DeleteIssueRepository,
			DeleteEventFn: func(id int64) event.Event { return &DeleteIssueRepositoryEvent{IssueRepositoryID: id} },
			Auditor:       hc.Auditor,

			CreateIdFilter: func(id int64) *entity.IssueRepositoryFilter { return &entity.IssueRepositoryFilter{Id: []*int64{&id}} },
		}),
	}
}

func (ir *issueRepositoryHandler) ListIssueRepositories(
	ctx context.Context,
	filter *entity.IssueRepositoryFilter,
	options *entity.ListOptions,
) (*entity.List[entity.IssueRepositoryResult], error) {
	return ir.List(ctx, filter, options)
}

func (ir *issueRepositoryHandler) CreateIssueRepository(
	ctx context.Context,
	issueRepository *entity.IssueRepository,
) (*entity.IssueRepository, error) {
	return ir.Create(ctx, issueRepository)
}

func (ir *issueRepositoryHandler) UpdateIssueRepository(
	ctx context.Context,
	issueRepository *entity.IssueRepository,
) (*entity.IssueRepository, error) {
	return ir.Update(ctx, issueRepository)
}

func (ir *issueRepositoryHandler) DeleteIssueRepository(ctx context.Context, id int64) error {
	return ir.Delete(ctx, id)
}
