// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package baseResolver

import (
	"context"

	"github.com/cloudoperators/heureka/internal/api/graphql/graph/model"
	"github.com/cloudoperators/heureka/internal/app"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/cloudoperators/heureka/internal/util"
	"github.com/sirupsen/logrus"
)

func SupportGroupBaseResolver(
	app app.Heureka,
	ctx context.Context,
	filter *model.SupportGroupFilter,
	first *int,
	after *string,
	orderBy []*model.SupportGroupOrderBy,
	parent *model.NodeParent,
) (*model.SupportGroupConnection, error) {
	requestedFields := GetPreloads(ctx)
	logrus.WithFields(logrus.Fields{
		"requestedFields": requestedFields,
		"parent":          parent,
	}).Debug("Called SupportGroupBaseResolver")

	var (
		serviceId []*int64
		userId    []*int64
		issueId   []*int64
	)

	if parent != nil {
		parentId := parent.Parent.GetID()

		pid, err := ParseCursor(&parentId)
		if err != nil {
			logrus.WithField("parent", parent).
				Error("SupportGroupBaseResolver: Error while parsing propagated parent ID'")

			return nil, ToGraphQLError(appErrors.InvalidArgumentError("SupportGroupBaseResolver", "SupportGroup", "Error while parsing propagated ID"))
		}

		switch parent.ParentName {
		case model.ServiceNodeName:
			serviceId = []*int64{pid}
		case model.UserNodeName:
			userId = []*int64{pid}
		case model.VulnerabilityNodeName:
			issueId = []*int64{pid}
		}
	}

	if filter == nil {
		filter = &model.SupportGroupFilter{}
	}

	f := &entity.SupportGroupFilter{
		Paginated: entity.Paginated{First: first, After: after},
		ServiceId: serviceId,
		UserId:    userId,
		CCRN:      filter.SupportGroupCcrn,
		State:     model.GetStateFilterType(filter.State),
		IssueId:   issueId,
	}

	opt := GetListOptions(requestedFields)
	for _, o := range orderBy {
		opt.Order = append(opt.Order, o.ToOrderEntity())
	}

	supportGroups, err := app.ListSupportGroups(ctx, f, opt)
	if err != nil {
		return nil, ToGraphQLError(appErrors.E(appErrors.Op("SupportGroupBaseResolver"), "SupportGroup", appErrors.Internal, err))
	}

	edges := buildEdges(supportGroups.Elements, func(result entity.SupportGroupResult) *model.SupportGroupEdge {
		sg := model.NewSupportGroup(result.SupportGroup)

		return &model.SupportGroupEdge{
			Node:   &sg,
			Cursor: result.Cursor(),
		}
	})

	tc := totalCountOf(supportGroups.TotalCount)

	connection := model.SupportGroupConnection{
		TotalCount: tc,
		Edges:      edges,
		PageInfo:   model.NewPageInfo(supportGroups.PageInfo),
	}

	return &connection, nil
}

func SupportGroupCcrnBaseResolver(
	app app.Heureka,
	ctx context.Context,
	filter *model.SupportGroupFilter,
) (*model.FilterItem, error) {
	requestedFields := GetPreloads(ctx)
	logrus.WithFields(logrus.Fields{
		"requestedFields": requestedFields,
	}).Debug("Called SupportGroupCcrnBaseResolver")

	var err error

	if filter == nil {
		filter = &model.SupportGroupFilter{}
	}

	var userIds []*int64

	if len(filter.UserIds) > 0 {
		userIds, err = util.ConvertStrToIntSlice(filter.UserIds)
		if err != nil {
			logrus.WithField("Filter", filter).
				Error("SupportGroupCcrnBaseResolver: Error while parsing 'UserIds'")

			return nil, ToGraphQLError(appErrors.InvalidArgumentError("SupportGroupCcrnBaseResolver", "SupportGroup", "unable to parse 'UserIds'"))
		}
	}

	f := &entity.SupportGroupFilter{
		Paginated: entity.Paginated{},
		UserId:    userIds,
		CCRN:      filter.SupportGroupCcrn,
		State:     model.GetStateFilterType(filter.State),
	}

	opt := GetListOptions(requestedFields)

	names, err := app.ListSupportGroupCcrns(ctx, f, opt)
	if err != nil {
		return nil, ToGraphQLError(appErrors.E(appErrors.Op("SupportGroupCcrnBaseResolver"), "SupportGroup", appErrors.Internal, err))
	}

	return toFilterItem(names, &FilterDisplaySupportGroupCcrn), nil
}
