// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package issue_variant

import (
	"context"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/event"
	"github.com/cloudoperators/heureka/internal/app/issue_repository"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/samber/lo"
)

type issueVariantHandler struct {
	common.BaseHandler[*entity.IssueVariant, entity.IssueVariantResult, *entity.IssueVariantFilter]
	repositoryService issue_repository.IssueRepositoryHandler
}

func NewIssueVariantHandler(
	hc common.HandlerContext,
	rs issue_repository.IssueRepositoryHandler,
) IssueVariantHandler {
	return &issueVariantHandler{
		BaseHandler: common.NewBaseHandler(hc, common.BaseConfig[*entity.IssueVariant, entity.IssueVariantResult, *entity.IssueVariantFilter]{
			Op:           appErrors.Op("issueVariantHandler"),
			Entity:       "IssueVariants",
			CursorEntity: "IssueVariantCursors",
			CountEntity:  "IssueVariantCount",
			GetFn:        hc.DB.GetIssueVariants,
			CursorsFn:    hc.DB.GetAllIssueVariantCursors,
			CountFn:      hc.DB.CountIssueVariants,
			ListEventFn: func(f *entity.IssueVariantFilter, o *entity.ListOptions, r *entity.List[entity.IssueVariantResult]) any {
				return &ListIssueVariantsEvent{Filter: f, Options: o, Results: r}
			},
			CreateFn:      hc.DB.CreateIssueVariant,
			CreateEventFn: func(iv *entity.IssueVariant) event.Event { return &CreateIssueVariantEvent{IssueVariant: iv} },
			UpdateFn:      hc.DB.UpdateIssueVariant,
			UpdateEventFn: func(iv *entity.IssueVariant) event.Event { return &UpdateIssueVariantEvent{IssueVariant: iv} },
			ConvertResult: func(ivr entity.IssueVariantResult) *entity.IssueVariant { return ivr.IssueVariant },
			DeleteFn:      hc.DB.DeleteIssueVariant,
			DeleteEventFn: func(id int64) event.Event { return &DeleteIssueVariantEvent{IssueVariantID: id} },
			Auditor:       hc.Auditor,

			CreateIdFilter: func(id int64) *entity.IssueVariantFilter { return &entity.IssueVariantFilter{Id: []*int64{&id}} },
		}),
		repositoryService: rs,
	}
}

func (ivh *issueVariantHandler) ListIssueVariants(
	ctx context.Context,
	filter *entity.IssueVariantFilter,
	options *entity.ListOptions,
) (*entity.List[entity.IssueVariantResult], error) {
	return ivh.List(ctx, filter, options)
}

func (ivh *issueVariantHandler) ListEffectiveIssueVariants(
	ctx context.Context,
	filter *entity.IssueVariantFilter,
	options *entity.ListOptions,
) (*entity.List[entity.IssueVariantResult], error) {
	op := appErrors.CallerOp()

	issueVariants, err := ivh.ListIssueVariants(ctx, filter, options)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "IssueVariants", "", err)
	}

	repositoryIds := lo.Map(
		issueVariants.Elements,
		func(item entity.IssueVariantResult, _ int) *int64 {
			return &item.IssueRepositoryId
		},
	)

	repositories, err := ivh.repositoryService.ListIssueRepositories(
		ctx,
		&entity.IssueRepositoryFilter{Id: repositoryIds},
		entity.NewListOptions(),
	)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "IssueRepositories", "", err)
	}

	maxPriorityIr := lo.MaxBy(
		repositories.Elements,
		func(item entity.IssueRepositoryResult, max entity.IssueRepositoryResult) bool {
			return item.Priority > max.Priority
		},
	)

	maxRepositoryIds := lo.FilterMap(
		repositories.Elements,
		func(item entity.IssueRepositoryResult, index int) (int64, bool) {
			if item.Priority == maxPriorityIr.Priority {
				return item.Id, true
			}

			return 0, false
		},
	)

	maxPriorityVariants := lo.Filter(
		issueVariants.Elements,
		func(item entity.IssueVariantResult, _ int) bool {
			return lo.Contains(maxRepositoryIds, item.IssueRepositoryId)
		},
	)

	ret := &entity.List[entity.IssueVariantResult]{Elements: maxPriorityVariants}
	ivh.PushEvent(&ListEffectiveIssueVariantsEvent{Filter: filter, Options: options, Results: ret})

	return ret, nil
}

func (ivh *issueVariantHandler) CreateIssueVariant(
	ctx context.Context,
	issueVariant *entity.IssueVariant,
) (*entity.IssueVariant, error) {
	return ivh.Create(ctx, issueVariant)
}

func (ivh *issueVariantHandler) UpdateIssueVariant(
	ctx context.Context,
	issueVariant *entity.IssueVariant,
) (*entity.IssueVariant, error) {
	return ivh.Update(ctx, issueVariant)
}

func (ivh *issueVariantHandler) DeleteIssueVariant(ctx context.Context, id int64) error {
	return ivh.Delete(ctx, id)
}
