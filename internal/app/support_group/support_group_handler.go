// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package support_group

import (
	"context"
	"fmt"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/event"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/cloudoperators/heureka/internal/openfga"
)

type supportGroupHandler struct {
	common.BaseHandler[*entity.SupportGroup, entity.SupportGroupResult, *entity.SupportGroupFilter]
}

func NewSupportGroupHandler(hc common.HandlerContext) SupportGroupHandler {
	return &supportGroupHandler{
		BaseHandler: common.NewBaseHandler(hc, common.BaseConfig[*entity.SupportGroup, entity.SupportGroupResult, *entity.SupportGroupFilter]{
			Op:              appErrors.Op("supportGroupHandler"),
			Entity:          "SupportGroups",
			CursorEntity:    "SupportGroupCursors",
			CountEntity:     "SupportGroupCount",
			GetFn:           hc.DB.GetSupportGroups,
			CursorsFn:       hc.DB.GetAllSupportGroupCursors,
			CountFn:         hc.DB.CountSupportGroups,
			Authz:           hc.Authz,
			AuthzObjectType: openfga.TypeSupportGroup,
			AuthzApplyFn: func(f *entity.SupportGroupFilter, ids []*int64) {
				f.Id = common.CombineFilterWithAccessibleIds(f.Id, ids)
			},
			ListEventFn: func(f *entity.SupportGroupFilter, o *entity.ListOptions, r *entity.List[entity.SupportGroupResult]) any {
				return &ListSupportGroupsEvent{Filter: f, Options: o, SupportGroups: r}
			},
			CreateFn:      hc.DB.CreateSupportGroup,
			CreateEventFn: func(sg *entity.SupportGroup) event.Event { return &CreateSupportGroupEvent{SupportGroup: sg} },
			UpdateFn:      hc.DB.UpdateSupportGroup,
			UpdateEventFn: func(sg *entity.SupportGroup) event.Event { return &UpdateSupportGroupEvent{SupportGroup: sg} },
			ConvertResult: func(sgr entity.SupportGroupResult) *entity.SupportGroup { return sgr.SupportGroup },
			DeleteFn:      hc.DB.DeleteSupportGroup,
			DeleteEventFn: func(id int64) event.Event { return &DeleteSupportGroupEvent{SupportGroupID: id} },
			Auditor:       hc.Auditor,

			CreateIdFilter: func(id int64) *entity.SupportGroupFilter { return &entity.SupportGroupFilter{Id: []*int64{&id}} },
		}),
	}
}

func (sgh *supportGroupHandler) GetSupportGroup(
	ctx context.Context,
	supportGroupId int64,
) (*entity.SupportGroup, error) {
	op := appErrors.CallerOp()

	currentUserId, err := common.GetCurrentUserId(ctx, sgh.DB())
	if err != nil {
		return nil, appErrors.InternalError(string(op), "SupportGroup", fmt.Sprint(supportGroupId), err)
	}

	hasPermission, err := sgh.Authz().CheckPermission(openfga.RelationInput{
		UserType:   openfga.TypeUser,
		UserId:     openfga.UserId(fmt.Sprint(currentUserId)),
		Relation:   openfga.RelCanView,
		ObjectType: openfga.TypeSupportGroup,
		ObjectId:   openfga.ObjectId(fmt.Sprint(supportGroupId)),
	})
	if err != nil {
		return nil, appErrors.InternalError(string(op), "SupportGroup", fmt.Sprint(supportGroupId), err)
	}

	if !hasPermission {
		return nil, appErrors.PermissionDeniedError(string(op), "SupportGroup", fmt.Sprint(supportGroupId))
	}

	result, err := sgh.ListSupportGroups(
		ctx,
		&entity.SupportGroupFilter{Id: []*int64{&supportGroupId}},
		entity.NewListOptions(),
	)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "SupportGroup", fmt.Sprint(supportGroupId), err)
	}

	if len(result.Elements) != 1 {
		return nil, appErrors.NotFoundError(string(op), "SupportGroup", fmt.Sprint(supportGroupId))
	}

	sgh.PushEvent(&GetSupportGroupEvent{
		SupportGroupID: supportGroupId,
		SupportGroup:   result.Elements[0].SupportGroup,
	})

	return result.Elements[0].SupportGroup, nil
}

func (sgh *supportGroupHandler) ListSupportGroups(
	ctx context.Context,
	filter *entity.SupportGroupFilter,
	options *entity.ListOptions,
) (*entity.List[entity.SupportGroupResult], error) {
	return sgh.List(ctx, filter, options)
}

func (sgh *supportGroupHandler) CreateSupportGroup(
	ctx context.Context,
	supportGroup *entity.SupportGroup,
) (*entity.SupportGroup, error) {
	return sgh.Create(ctx, supportGroup)
}

func (sgh *supportGroupHandler) UpdateSupportGroup(
	ctx context.Context,
	supportGroup *entity.SupportGroup,
) (*entity.SupportGroup, error) {
	return sgh.Update(ctx, supportGroup)
}

func (sgh *supportGroupHandler) DeleteSupportGroup(ctx context.Context, id int64) error {
	return sgh.Delete(ctx, id)
}

func (sgh *supportGroupHandler) AddServiceToSupportGroup(
	ctx context.Context,
	supportGroupId int64,
	serviceId int64,
) (*entity.SupportGroup, error) {
	op := appErrors.CallerOp()

	if err := sgh.DB().AddServiceToSupportGroup(supportGroupId, serviceId); err != nil {
		return nil, appErrors.InternalError(string(op), "SupportGroup", fmt.Sprint(supportGroupId), err)
	}

	sgh.PushEvent(&AddServiceToSupportGroupEvent{SupportGroupID: supportGroupId, ServiceID: serviceId})

	return sgh.GetSupportGroup(ctx, supportGroupId)
}

func (sgh *supportGroupHandler) RemoveServiceFromSupportGroup(
	ctx context.Context,
	supportGroupId int64,
	serviceId int64,
) (*entity.SupportGroup, error) {
	op := appErrors.CallerOp()

	if err := sgh.DB().RemoveServiceFromSupportGroup(supportGroupId, serviceId); err != nil {
		return nil, appErrors.InternalError(string(op), "SupportGroup", fmt.Sprint(supportGroupId), err)
	}

	sgh.PushEvent(&RemoveServiceFromSupportGroupEvent{SupportGroupID: supportGroupId, ServiceID: serviceId})

	return sgh.GetSupportGroup(ctx, supportGroupId)
}

func (sgh *supportGroupHandler) AddUserToSupportGroup(
	ctx context.Context,
	supportGroupId int64,
	userId int64,
) (*entity.SupportGroup, error) {
	op := appErrors.CallerOp()

	if err := sgh.DB().AddUserToSupportGroup(supportGroupId, userId); err != nil {
		return nil, appErrors.InternalError(string(op), "SupportGroup", fmt.Sprint(supportGroupId), err)
	}

	sgh.PushEvent(&AddUserToSupportGroupEvent{SupportGroupID: supportGroupId, UserID: userId})

	return sgh.GetSupportGroup(ctx, supportGroupId)
}

func (sgh *supportGroupHandler) RemoveUserFromSupportGroup(
	ctx context.Context,
	supportGroupId int64,
	userId int64,
) (*entity.SupportGroup, error) {
	op := appErrors.CallerOp()

	if err := sgh.DB().RemoveUserFromSupportGroup(supportGroupId, userId); err != nil {
		return nil, appErrors.InternalError(string(op), "SupportGroup", fmt.Sprint(supportGroupId), err)
	}

	sgh.PushEvent(&RemoveUserFromSupportGroupEvent{SupportGroupID: supportGroupId, UserID: userId})

	return sgh.GetSupportGroup(ctx, supportGroupId)
}

func (sgh *supportGroupHandler) ListSupportGroupCcrns(
	ctx context.Context,
	filter *entity.SupportGroupFilter,
	options *entity.ListOptions,
) ([]string, error) {
	op := appErrors.CallerOp()

	ccrns, err := sgh.DB().GetSupportGroupCcrns(ctx, filter)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "SupportGroupCcrns", "", err)
	}

	sgh.PushEvent(&ListSupportGroupCcrnsEvent{Filter: filter, Options: options, Ccrns: ccrns})

	return ccrns, nil
}
