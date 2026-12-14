// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package component

import (
	"context"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/event"
	"github.com/cloudoperators/heureka/internal/cache"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/cloudoperators/heureka/internal/openfga"
)

type componentHandler struct {
	common.BaseHandler[*entity.Component, entity.ComponentResult, *entity.ComponentFilter]
}

func NewComponentHandler(hc common.HandlerContext) ComponentHandler {
	return &componentHandler{
		BaseHandler: common.NewBaseHandler(hc, common.BaseConfig[*entity.Component, entity.ComponentResult, *entity.ComponentFilter]{
			Op:              appErrors.Op("componentHandler"),
			Entity:          "Components",
			CursorEntity:    "ComponentCursors",
			CountEntity:     "ComponentCount",
			GetFn:           hc.DB.GetComponents,
			CursorsFn:       hc.DB.GetAllComponentCursors,
			CountFn:         hc.DB.CountComponents,
			Authz:           hc.Authz,
			AuthzObjectType: openfga.TypeComponent,
			AuthzApplyFn: func(f *entity.ComponentFilter, ids []*int64) {
				f.Id = common.CombineFilterWithAccessibleIds(f.Id, ids)
			},
			ListEventFn: func(f *entity.ComponentFilter, o *entity.ListOptions, r *entity.List[entity.ComponentResult]) any {
				return &ListComponentsEvent{Filter: f, Options: o, Components: r}
			},
			CreateFn:      hc.DB.CreateComponent,
			CreateEventFn: func(c *entity.Component) event.Event { return &CreateComponentEvent{Component: c} },
			UpdateFn:      hc.DB.UpdateComponent,
			UpdateEventFn: func(c *entity.Component) event.Event { return &UpdateComponentEvent{Component: c} },
			ConvertResult: func(cr entity.ComponentResult) *entity.Component { return cr.Component },
			DeleteFn:      hc.DB.DeleteComponent,
			DeleteEventFn: func(id int64) event.Event { return &DeleteComponentEvent{ComponentID: id} },
			Auditor:       hc.Auditor,

			CreateIdFilter: func(id int64) *entity.ComponentFilter { return &entity.ComponentFilter{Id: []*int64{&id}} },
		}),
	}
}

func (ch *componentHandler) ListComponents(
	ctx context.Context,
	filter *entity.ComponentFilter,
	options *entity.ListOptions,
) (*entity.List[entity.ComponentResult], error) {
	return ch.List(ctx, filter, options)
}

func (ch *componentHandler) CreateComponent(
	ctx context.Context,
	component *entity.Component,
) (*entity.Component, error) {
	return ch.Create(ctx, component)
}

func (ch *componentHandler) UpdateComponent(
	ctx context.Context,
	component *entity.Component,
) (*entity.Component, error) {
	return ch.Update(ctx, component)
}

func (ch *componentHandler) DeleteComponent(ctx context.Context, id int64) error {
	return ch.Delete(ctx, id)
}

func (ch *componentHandler) ListComponentCcrns(
	ctx context.Context,
	filter *entity.ComponentFilter,
	options *entity.ListOptions,
) ([]string, error) {
	op := appErrors.CallerOp()

	componentCcrns, err := cache.CallCached[[]string](
		ch.Cache(),
		cache.NewCacheCallParams(
			common.DefaultCacheTTL,
			ctx,
			"GetComponentCcrns",
			ch.DB().GetComponentCcrns,
			filter,
		),
	)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "ComponentCcrns", "", err)
	}

	ch.PushEvent(&ListComponentCcrnsEvent{Filter: filter, Options: options, CCRNs: componentCcrns})

	return componentCcrns, nil
}

func (ch *componentHandler) GetComponentVulnerabilityCounts(
	ctx context.Context,
	filter *entity.ComponentFilter,
) ([]entity.IssueSeverityCounts, error) {
	op := appErrors.CallerOp()

	counts, err := ch.DB().CountComponentVulnerabilities(ctx, filter)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "ComponentVulnerabilityCounts", "", err)
	}

	ch.PushEvent(&GetComponentIssueSeverityCountsEvent{Filter: filter, Counts: counts})

	return counts, nil
}
