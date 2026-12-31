// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package comment

import (
	"errors"

	"github.com/cloudoperators/heureka/internal/app/event"
	"github.com/cloudoperators/heureka/internal/database"
	"github.com/cloudoperators/heureka/internal/entity"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/cloudoperators/heureka/internal/openfga"
	"github.com/sirupsen/logrus"
)

const (
	ListCommentsEventName  event.EventName = "ListComments"
	CreateCommentEventName event.EventName = "CreateComment"
)

type ListCommentsEvent struct {
	Filter  any
	Options any
	Results any
}

func (e *ListCommentsEvent) Name() event.EventName {
	return ListCommentsEventName
}

type CreateCommentEvent struct {
	Comment any
}

func (e *CreateCommentEvent) Name() event.EventName {
	return CreateCommentEventName
}

// OnCommentCreateAuthz is a handler for the CreateCommentEvent
// It creates an OpenFGA relation tuple linking the comment to its parent issue match
func OnCommentCreateAuthz(db database.Database, e event.Event, authz openfga.Authorization) {
	op := appErrors.CallerOp()

	l := logrus.WithFields(logrus.Fields{
		"event":   "OnCommentCreateAuthz",
		"payload": e,
	})

	createEvent, ok := e.(*CreateCommentEvent)
	if !ok {
		wrappedErr := appErrors.InternalError(string(op), "Comment", "", errors.New("OnCommentCreateAuthz: triggered with wrong event type"))
		l.Error(wrappedErr)

		return
	}

	comment, ok := createEvent.Comment.(*entity.Comment)
	if !ok || comment == nil {
		wrappedErr := appErrors.InternalError(string(op), "Comment", "", errors.New("OnCommentCreateAuthz: event does not contain a comment"))
		l.Error(wrappedErr)

		return
	}

	relations := []openfga.RelationInput{
		{
			UserType:   openfga.TypeIssueMatch,
			UserId:     openfga.UserIdFromInt(comment.IssueMatchId),
			Relation:   openfga.RelIssueMatch,
			ObjectType: openfga.TypeComment,
			ObjectId:   openfga.ObjectIdFromInt(comment.Id),
		},
	}

	if err := authz.AddRelationBulk(relations); err != nil {
		wrappedErr := appErrors.InternalError(string(op), "Comment", "", err)
		l.Error(wrappedErr)
	}
}
