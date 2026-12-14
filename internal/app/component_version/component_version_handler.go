// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package component_version

import (
	"context"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/event"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/cloudoperators/heureka/internal/openfga"
)

type componentVersionHandler struct {
	common.BaseHandler[*entity.ComponentVersion, entity.ComponentVersionResult, *entity.ComponentVersionFilter]
}

func NewComponentVersionHandler(hc common.HandlerContext) ComponentVersionHandler {
	return &componentVersionHandler{
		BaseHandler: common.NewBaseHandler(hc, common.BaseConfig[*entity.ComponentVersion, entity.ComponentVersionResult, *entity.ComponentVersionFilter]{
			Op:              appErrors.Op("componentVersionHandler"),
			Entity:          "ComponentVersions",
			CursorEntity:    "ComponentVersionCursors",
			CountEntity:     "ComponentVersionCount",
			GetFn:           hc.DB.GetComponentVersions,
			CursorsFn:       hc.DB.GetAllComponentVersionCursors,
			CountFn:         hc.DB.CountComponentVersions,
			Authz:           hc.Authz,
			AuthzObjectType: openfga.TypeComponent,
			AuthzApplyFn: func(f *entity.ComponentVersionFilter, ids []*int64) {
				f.ComponentId = common.CombineFilterWithAccessibleIds(f.ComponentId, ids)
			},
			ListEventFn: func(f *entity.ComponentVersionFilter, o *entity.ListOptions, r *entity.List[entity.ComponentVersionResult]) any {
				return &ListComponentVersionsEvent{Filter: f, Options: o, ComponentVersions: r}
			},
			CreateFn: hc.DB.CreateComponentVersion,
			CreateEventFn: func(cv *entity.ComponentVersion) event.Event {
				return &CreateComponentVersionEvent{ComponentVersion: cv}
			},
			UpdateFn: hc.DB.UpdateComponentVersion,
			UpdateEventFn: func(cv *entity.ComponentVersion) event.Event {
				return &UpdateComponentVersionEvent{ComponentVersion: cv}
			},
			ConvertResult: func(cvr entity.ComponentVersionResult) *entity.ComponentVersion { return cvr.ComponentVersion },
			DeleteFn:      hc.DB.DeleteComponentVersion,
			DeleteEventFn: func(id int64) event.Event { return &DeleteComponentVersionEvent{ComponentVersionID: id} },
			Auditor:       hc.Auditor,

			CreateIdFilter: func(id int64) *entity.ComponentVersionFilter {
				return &entity.ComponentVersionFilter{Id: []*int64{&id}}
			},
		}),
	}
}

func (cvh *componentVersionHandler) ListComponentVersions(
	ctx context.Context,
	filter *entity.ComponentVersionFilter,
	options *entity.ListOptions,
) (*entity.List[entity.ComponentVersionResult], error) {
	return cvh.List(ctx, filter, options)
}

func (cvh *componentVersionHandler) CreateComponentVersion(
	ctx context.Context,
	componentVersion *entity.ComponentVersion,
) (*entity.ComponentVersion, error) {
	// Persist is_outdated. A caller that already computed a definitive verdict
	// (the keppel scanner, which resolves a floating running tag to the semver tag
	// its digest carries) supplies it directly; otherwise derive it from the
	// running tag vs the latest registry version.
	if componentVersion.IsOutdated == nil {
		componentVersion.IsOutdated = entity.IsVersionOutdated(componentVersion.Tag, componentVersion.LatestVersion)
	}

	return cvh.Create(ctx, componentVersion)
}

func (cvh *componentVersionHandler) UpdateComponentVersion(
	ctx context.Context,
	componentVersion *entity.ComponentVersion,
) (*entity.ComponentVersion, error) {
	op := appErrors.CallerOp()

	// Recompute is_outdated from the MERGED state: a scanner update is sparse
	// (k8s-assets sets tag, keppel sets latestVersion in separate runs), so load
	// the stored row and fall back to its values for whichever field this update
	// omits before deriving the flag.
	existing, err := cvh.ListComponentVersions(
		ctx,
		&entity.ComponentVersionFilter{Id: []*int64{&componentVersion.Id}},
		entity.NewListOptions(),
	)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "ComponentVersion", "", err)
	}

	effectiveTag := componentVersion.Tag

	effectiveLatest := componentVersion.LatestVersion

	var storedOutdated *bool

	if len(existing.Elements) == 1 {
		stored := existing.Elements[0].ComponentVersion
		if effectiveTag == "" {
			effectiveTag = stored.Tag
		}

		if effectiveLatest == nil {
			effectiveLatest = stored.LatestVersion
		}

		storedOutdated = stored.IsOutdated
	}

	// Precedence for is_outdated:
	//  1. a verdict supplied by the caller (the keppel scanner resolves a floating
	//     running tag to the semver its digest carries) is authoritative;
	//  2. otherwise derive it from the merged running tag vs latest version;
	//  3. if that is not comparable (e.g. a sparse k8s-assets run that only
	//     re-asserts a "latest" tag), keep the stored verdict rather than
	//     resetting it to nil.
	if componentVersion.IsOutdated == nil {
		if derived := entity.IsVersionOutdated(effectiveTag, effectiveLatest); derived != nil {
			componentVersion.IsOutdated = derived
		} else {
			componentVersion.IsOutdated = storedOutdated
		}
	}

	return cvh.Update(ctx, componentVersion)
}

func (cvh *componentVersionHandler) DeleteComponentVersion(ctx context.Context, id int64) error {
	return cvh.Delete(ctx, id)
}
