// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package baseResolver

import (
	"context"

	"github.com/cloudoperators/heureka/internal/api/graphql/graph/model"
	"github.com/cloudoperators/heureka/internal/app"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/sirupsen/logrus"
)

func SingleComponentBaseResolver(
	app app.Heureka,
	ctx context.Context,
	parent *model.NodeParent,
) (*model.Component, error) {
	return singleNodeByChildIds(
		ctx,
		"SingleComponentBaseResolver",
		parent,
		ToGraphQLError(appErrors.InvalidArgumentError("SingleComponentBaseResolver", "Component", "No parent provided")),
		ToGraphQLError(appErrors.E(appErrors.Op("SingleComponentBaseResolver"), "Component", appErrors.Internal, "found multiple components")),
		func(ctx context.Context, ids []*int64) ([]entity.ComponentResult, error) {
			components, err := app.ListComponents(ctx, &entity.ComponentFilter{Id: ids}, &entity.ListOptions{})
			if err != nil {
				return nil, ToGraphQLError(appErrors.E(appErrors.Op("SingleComponentBaseResolver"), "Component", appErrors.Internal, err))
			}

			return components.Elements, nil
		},
		func(cr entity.ComponentResult) model.Component {
			return model.NewComponent(cr.Component)
		},
	)
}

func ComponentBaseResolver(
	app app.Heureka,
	ctx context.Context,
	filter *model.ComponentFilter,
	first *int,
	after *string,
	parent *model.NodeParent,
) (*model.ComponentConnection, error) {
	requestedFields := GetPreloads(ctx)
	logrus.WithFields(logrus.Fields{
		"requestedFields": requestedFields,
		"parent":          parent,
	}).Debug("Called ComponentBaseResolver")

	if filter == nil {
		filter = &model.ComponentFilter{}
	}

	f := &entity.ComponentFilter{
		Paginated: entity.Paginated{First: first, After: after},
		CCRN:      filter.ComponentCcrn,
		State:     model.GetStateFilterType(filter.State),
	}

	opt := GetListOptions(requestedFields)

	components, err := app.ListComponents(ctx, f, opt)
	if err != nil {
		return nil, ToGraphQLError(appErrors.E(appErrors.Op("ComponentBaseResolver"), "Component", appErrors.Internal, err))
	}

	edges := buildEdges(components.Elements, func(result entity.ComponentResult) *model.ComponentEdge {
		c := model.NewComponent(result.Component)

		return &model.ComponentEdge{
			Node:   &c,
			Cursor: result.Cursor(),
		}
	})

	tc := totalCountOf(components.TotalCount)

	connection := model.ComponentConnection{
		TotalCount: tc,
		Edges:      edges,
		PageInfo:   model.NewPageInfo(components.PageInfo),
	}

	return &connection, nil
}

func ComponentCcrnBaseResolver(
	app app.Heureka,
	ctx context.Context,
	filter *model.ComponentFilter,
) (*model.FilterItem, error) {
	requestedFields := GetPreloads(ctx)
	logrus.WithFields(logrus.Fields{
		"requestedFields": requestedFields,
	}).Debug("Called ComponentCcrnBaseResolver")

	if filter == nil {
		filter = &model.ComponentFilter{}
	}

	f := &entity.ComponentFilter{
		Paginated: entity.Paginated{},
		CCRN:      filter.ComponentCcrn,
	}

	opt := GetListOptions(requestedFields)

	names, err := app.ListComponentCcrns(ctx, f, opt)
	if err != nil {
		return nil, ToGraphQLError(appErrors.E(appErrors.Op("ComponentCcrnBaseResolver"), "Component", appErrors.Internal, err))
	}

	return toFilterItem(names, &FilterDisplayComponentCcrn), nil
}

func ComponentIssueCountsBaseResolver(
	app app.Heureka,
	ctx context.Context,
	filter *model.ComponentFilter,
	parent *model.NodeParent,
) (*model.SeverityCounts, error) {
	requestedFields := GetPreloads(ctx)
	logrus.WithFields(logrus.Fields{
		"requestedFields": requestedFields,
	}).Debug("Called ComponentIssueCountsBaseResolver")

	if filter == nil {
		filter = &model.ComponentFilter{}
	}

	var (
		componentId []*int64
		err         error
	)

	if parent != nil {
		var pid *int64

		if parent.Parent != nil {
			parentId := parent.Parent.GetID()

			pid, err = ParseCursor(&parentId)
			if err != nil {
				return nil, ToGraphQLError(appErrors.InvalidArgumentError("ComponentIssueCountsBaseResolver", "Issue", "Error while parsing propagated ID"))
			}
		}

		switch parent.ParentName {
		case model.ImageNodeName:
			componentId = []*int64{pid}
		}
	}

	f := &entity.ComponentFilter{
		Id:          componentId,
		ServiceCCRN: filter.ServiceCcrn,
	}

	var severityCounts model.SeverityCounts

	counts, err := app.GetComponentVulnerabilityCounts(ctx, f)
	if err != nil {
		return nil, ToGraphQLError(err)
	}

	for _, c := range counts {
		severityCounts.Critical += int(c.Critical)
		severityCounts.High += int(c.High)
		severityCounts.Medium += int(c.Medium)
		severityCounts.Low += int(c.Low)
		severityCounts.None += int(c.None)
		severityCounts.Total += int(c.Total)
	}

	return &severityCounts, nil
}
