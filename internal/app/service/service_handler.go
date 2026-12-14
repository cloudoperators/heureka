// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"fmt"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/event"
	"github.com/cloudoperators/heureka/internal/cache"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/cloudoperators/heureka/internal/openfga"
)

type serviceHandler struct {
	common.BaseHandler[*entity.Service, entity.ServiceResult, *entity.ServiceFilter]
}

func NewServiceHandler(hc common.HandlerContext) ServiceHandler {
	return &serviceHandler{
		BaseHandler: common.NewBaseHandler(hc, common.BaseConfig[*entity.Service, entity.ServiceResult, *entity.ServiceFilter]{
			Op:                    appErrors.Op("serviceHandler"),
			Entity:                "Services",
			CursorEntity:          "ServiceCursors",
			CountEntity:           "ServiceCount",
			GetFn:                 hc.DB.GetServices,
			GetWithAggregationsFn: hc.DB.GetServicesWithAggregations,
			CursorsFn:             hc.DB.GetAllServiceCursors,
			CountFn:               hc.DB.CountServices,
			Authz:                 hc.Authz,
			AuthzObjectType:       openfga.TypeSupportGroup,
			AuthzApplyFn: func(f *entity.ServiceFilter, ids []*int64) {
				f.SupportGroupId = common.CombineFilterWithAccessibleIds(f.SupportGroupId, ids)
			},
			ListEventFn: func(f *entity.ServiceFilter, o *entity.ListOptions, r *entity.List[entity.ServiceResult]) any {
				return &ListServicesEvent{Filter: f, Options: o, Services: r}
			},
			CreateFn:      hc.DB.CreateService,
			CreateEventFn: func(s *entity.Service) event.Event { return &CreateServiceEvent{Service: s} },
			UpdateFn:      hc.DB.UpdateService,
			UpdateEventFn: func(s *entity.Service) event.Event { return &UpdateServiceEvent{Service: s} },
			ConvertResult: func(sr entity.ServiceResult) *entity.Service { return sr.Service },
			DeleteFn:      hc.DB.DeleteService,
			DeleteEventFn: func(id int64) event.Event { return &DeleteServiceEvent{ServiceID: id} },
			Auditor:       hc.Auditor,

			CreateIdFilter: func(id int64) *entity.ServiceFilter { return &entity.ServiceFilter{Id: []*int64{&id}} },
		}),
	}
}

func (sh *serviceHandler) GetService(ctx context.Context, serviceId int64) (*entity.Service, error) {
	op := appErrors.CallerOp()

	currentUserId, err := common.GetCurrentUserId(ctx, sh.DB())
	if err != nil {
		return nil, appErrors.InternalError(string(op), "Service", fmt.Sprint(serviceId), err)
	}

	hasPermission, err := sh.Authz().CheckPermission(openfga.RelationInput{
		UserType:   openfga.TypeUser,
		UserId:     openfga.UserId(fmt.Sprint(currentUserId)),
		Relation:   openfga.RelCanView,
		ObjectType: openfga.TypeService,
		ObjectId:   openfga.ObjectId(fmt.Sprint(serviceId)),
	})
	if err != nil {
		return nil, appErrors.InternalError(string(op), "Service", fmt.Sprint(serviceId), err)
	}

	if !hasPermission {
		return nil, appErrors.PermissionDeniedError(string(op), "Service", fmt.Sprint(serviceId))
	}

	result, err := sh.ListServices(ctx, &entity.ServiceFilter{Id: []*int64{&serviceId}}, entity.NewListOptions())
	if err != nil {
		return nil, appErrors.InternalError(string(op), "Service", fmt.Sprint(serviceId), err)
	}

	if len(result.Elements) != 1 {
		return nil, appErrors.NotFoundError(string(op), "Service", fmt.Sprint(serviceId))
	}

	sh.PushEvent(&GetServiceEvent{ServiceID: serviceId, Service: result.Elements[0].Service})

	return result.Elements[0].Service, nil
}

func (sh *serviceHandler) ListServices(
	ctx context.Context,
	filter *entity.ServiceFilter,
	options *entity.ListOptions,
) (*entity.List[entity.ServiceResult], error) {
	return sh.List(ctx, filter, options)
}

func (sh *serviceHandler) CreateService(ctx context.Context, service *entity.Service) (*entity.Service, error) {
	return sh.Create(ctx, service)
}

func (sh *serviceHandler) UpdateService(ctx context.Context, service *entity.Service) (*entity.Service, error) {
	return sh.Update(ctx, service)
}

func (sh *serviceHandler) DeleteService(ctx context.Context, id int64) error {
	return sh.Delete(ctx, id)
}

func (sh *serviceHandler) AddOwnerToService(ctx context.Context, serviceId, ownerId int64) (*entity.Service, error) {
	op := appErrors.CallerOp()

	if err := sh.DB().AddOwnerToService(serviceId, ownerId); err != nil {
		return nil, appErrors.InternalError(string(op), "Service", fmt.Sprint(serviceId), err)
	}

	sh.PushEvent(&AddOwnerToServiceEvent{ServiceID: serviceId, OwnerID: ownerId})

	return sh.GetService(ctx, serviceId)
}

func (sh *serviceHandler) RemoveOwnerFromService(ctx context.Context, serviceId, ownerId int64) (*entity.Service, error) {
	op := appErrors.CallerOp()

	if err := sh.DB().RemoveOwnerFromService(serviceId, ownerId); err != nil {
		return nil, appErrors.InternalError(string(op), "Service", fmt.Sprint(serviceId), err)
	}

	sh.PushEvent(&RemoveOwnerFromServiceEvent{ServiceID: serviceId, OwnerID: ownerId})

	return sh.GetService(ctx, serviceId)
}

func (sh *serviceHandler) AddIssueRepositoryToService(
	ctx context.Context,
	serviceId, issueRepositoryId, priority int64,
) (*entity.Service, error) {
	op := appErrors.CallerOp()

	if err := sh.DB().AddIssueRepositoryToService(serviceId, issueRepositoryId, priority); err != nil {
		return nil, appErrors.InternalError(string(op), "Service", fmt.Sprint(serviceId), err)
	}

	sh.PushEvent(&AddIssueRepositoryToServiceEvent{ServiceID: serviceId, RepositoryID: issueRepositoryId})

	return sh.GetService(ctx, serviceId)
}

func (sh *serviceHandler) RemoveIssueRepositoryFromService(
	ctx context.Context,
	serviceId, issueRepositoryId int64,
) (*entity.Service, error) {
	op := appErrors.CallerOp()

	if err := sh.DB().RemoveIssueRepositoryFromService(serviceId, issueRepositoryId); err != nil {
		return nil, appErrors.InternalError(string(op), "Service", fmt.Sprint(serviceId), err)
	}

	sh.PushEvent(&RemoveIssueRepositoryFromServiceEvent{ServiceID: serviceId, RepositoryID: issueRepositoryId})

	return sh.GetService(ctx, serviceId)
}

func (sh *serviceHandler) ListServiceCcrns(
	ctx context.Context,
	filter *entity.ServiceFilter,
	options *entity.ListOptions,
) ([]string, error) {
	op := appErrors.CallerOp()

	ccrns, err := cache.CallCached[[]string](
		sh.Cache(),
		cache.NewCacheCallParams(common.DefaultCacheTTL, ctx, "GetServiceCcrns", sh.DB().GetServiceCcrns, filter),
	)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "ServiceCcrns", "", err)
	}

	sh.PushEvent(&ListServiceCcrnsEvent{Filter: filter, Options: options, Ccrns: ccrns})

	return ccrns, nil
}

func (sh *serviceHandler) ListServiceDomains(
	ctx context.Context,
	filter *entity.ServiceFilter,
	options *entity.ListOptions,
) ([]string, error) {
	op := appErrors.CallerOp()

	domains, err := cache.CallCached[[]string](
		sh.Cache(),
		cache.NewCacheCallParams(common.DefaultCacheTTL, ctx, "GetServiceDomains", sh.DB().GetServiceDomains, filter),
	)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "ServiceDomains", "", err)
	}

	sh.PushEvent(&ListServiceDomainsEvent{Filter: filter, Options: options, Domains: domains})

	return domains, nil
}

func (sh *serviceHandler) ListServiceRegions(
	ctx context.Context,
	filter *entity.ServiceFilter,
	options *entity.ListOptions,
) ([]string, error) {
	op := appErrors.CallerOp()

	regions, err := cache.CallCached[[]string](
		sh.Cache(),
		cache.NewCacheCallParams(common.DefaultCacheTTL, ctx, "GetServiceRegions", sh.DB().GetServiceRegions, filter),
	)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "ServiceRegions", "", err)
	}

	sh.PushEvent(&ListServiceRegionsEvent{Filter: filter, Options: options, Regions: regions})

	return regions, nil
}

func (sh *serviceHandler) ListOwnersByServiceIDs(
	ctx context.Context,
	serviceIDs []int64,
) (map[int64][]entity.User, error) {
	op := appErrors.CallerOp()

	owners, err := cache.CallCached[map[int64][]entity.User](
		sh.Cache(),
		cache.NewCacheCallParams(common.DefaultCacheTTL, ctx, "GetOwnersByServiceIDs", sh.DB().GetOwnersByServiceIDs, serviceIDs),
	)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "Owners", "", err)
	}

	return owners, nil
}

func (sh *serviceHandler) ListSupportGroupsByServiceIDs(
	ctx context.Context,
	serviceIDs []int64,
) (map[int64][]entity.SupportGroup, error) {
	op := appErrors.CallerOp()

	supportGroups, err := cache.CallCached[map[int64][]entity.SupportGroup](
		sh.Cache(),
		cache.NewCacheCallParams(common.DefaultCacheTTL, ctx, "GetSupportGroupsByServiceIDs", sh.DB().GetSupportGroupsByServiceIDs, serviceIDs),
	)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "SupportGroups", "", err)
	}

	return supportGroups, nil
}

func (sh *serviceHandler) ListIssueCountsByServiceIDs(
	ctx context.Context,
	serviceIDs []int64,
) (map[int64]entity.IssueSeverityCounts, error) {
	op := appErrors.CallerOp()

	issueCounts, err := cache.CallCached[map[int64]entity.IssueSeverityCounts](
		sh.Cache(),
		cache.NewCacheCallParams(common.DefaultCacheTTL, ctx, "GetIssueCountsByServiceIDs", sh.DB().GetIssueCountsByServiceIDs, serviceIDs),
	)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "IssueCounts", "", err)
	}

	return issueCounts, nil
}
