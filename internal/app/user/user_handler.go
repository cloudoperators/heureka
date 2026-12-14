// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package user

import (
	"context"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/event"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/cloudoperators/heureka/internal/openfga"
)

type userHandler struct {
	common.BaseHandler[*entity.User, entity.UserResult, *entity.UserFilter]
}

func NewUserHandler(hc common.HandlerContext) UserHandler {
	return &userHandler{
		BaseHandler: common.NewBaseHandler(hc, common.BaseConfig[*entity.User, entity.UserResult, *entity.UserFilter]{
			Op:              appErrors.Op("userHandler"),
			Entity:          "Users",
			CursorEntity:    "UserCursors",
			CountEntity:     "UserCount",
			GetFn:           hc.DB.GetUsers,
			CursorsFn:       hc.DB.GetAllUserCursors,
			CountFn:         hc.DB.CountUsers,
			Authz:           hc.Authz,
			AuthzObjectType: openfga.TypeSupportGroup,
			AuthzApplyFn: func(f *entity.UserFilter, ids []*int64) {
				f.SupportGroupId = common.CombineFilterWithAccessibleIds(f.SupportGroupId, ids)
			},
			ListEventFn: func(f *entity.UserFilter, o *entity.ListOptions, r *entity.List[entity.UserResult]) any {
				return &ListUsersEvent{Filter: f, Options: o, Users: r}
			},
			CreateFn:      hc.DB.CreateUser,
			CreateEventFn: func(u *entity.User) event.Event { return &CreateUserEvent{User: u} },
			UpdateFn:      hc.DB.UpdateUser,
			UpdateEventFn: func(u *entity.User) event.Event { return &UpdateUserEvent{User: u} },
			ConvertResult: func(ur entity.UserResult) *entity.User { return ur.User },
			DeleteFn:      hc.DB.DeleteUser,
			DeleteEventFn: func(id int64) event.Event { return &DeleteUserEvent{UserID: id} },
			Auditor:       hc.Auditor,

			CreateIdFilter: func(id int64) *entity.UserFilter { return &entity.UserFilter{Id: []*int64{&id}} },
		}),
	}
}

func (u *userHandler) ListUsers(
	ctx context.Context,
	filter *entity.UserFilter,
	options *entity.ListOptions,
) (*entity.List[entity.UserResult], error) {
	return u.List(ctx, filter, options)
}

func (u *userHandler) CreateUser(ctx context.Context, user *entity.User) (*entity.User, error) {
	return u.Create(ctx, user)
}

func (u *userHandler) UpdateUser(ctx context.Context, user *entity.User) (*entity.User, error) {
	return u.Update(ctx, user)
}

func (u *userHandler) DeleteUser(ctx context.Context, id int64) error {
	return u.Delete(ctx, id)
}

func (u *userHandler) ListUserNames(
	ctx context.Context,
	filter *entity.UserFilter,
	options *entity.ListOptions,
) ([]string, error) {
	op := appErrors.CallerOp()

	userNames, err := u.DB().GetUserNames(ctx, filter)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "UserNames", "", err)
	}

	u.PushEvent(&ListUserNamesEvent{Filter: filter, Options: options, Names: userNames})

	return userNames, nil
}

func (u *userHandler) ListUniqueUserIDs(
	ctx context.Context,
	filter *entity.UserFilter,
	options *entity.ListOptions,
) ([]string, error) {
	op := appErrors.CallerOp()

	uniqueUserIDs, err := u.DB().GetUniqueUserIDs(ctx, filter)
	if err != nil {
		return nil, appErrors.InternalError(string(op), "UniqueUserIDs", "", err)
	}

	u.PushEvent(&ListUniqueUserIDsEvent{Filter: filter, Options: options, IDs: uniqueUserIDs})

	return uniqueUserIDs, nil
}

func (u *userHandler) ListUserNamesAndIds(
	ctx context.Context,
	filter *entity.UserFilter,
	options *entity.ListOptions,
) ([]string, []string, error) {
	op := appErrors.CallerOp()

	users, err := u.DB().GetUsers(ctx, filter, options.Order)
	if err != nil {
		return nil, nil, appErrors.InternalError(string(op), "Users", "", err)
	}

	names := []string{}
	ids := []string{}

	for _, user := range users {
		names = append(names, user.Name)
		ids = append(ids, user.UniqueUserID)
	}

	u.PushEvent(&ListUserNamesAndIdsEvent{Filter: filter, Options: options, Names: names, Ids: ids})

	return names, ids, nil
}
