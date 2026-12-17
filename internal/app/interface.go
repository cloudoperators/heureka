// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"

	"github.com/cloudoperators/heureka/internal/app/comment"
	"github.com/cloudoperators/heureka/internal/app/component"
	"github.com/cloudoperators/heureka/internal/app/component_instance"
	"github.com/cloudoperators/heureka/internal/app/component_version"
	"github.com/cloudoperators/heureka/internal/app/issue"
	"github.com/cloudoperators/heureka/internal/app/issue_match"
	"github.com/cloudoperators/heureka/internal/app/issue_repository"
	"github.com/cloudoperators/heureka/internal/app/issue_variant"
	"github.com/cloudoperators/heureka/internal/app/patch"
	"github.com/cloudoperators/heureka/internal/app/recommendation"
	"github.com/cloudoperators/heureka/internal/app/remediation"
	"github.com/cloudoperators/heureka/internal/app/scanner_run"
	"github.com/cloudoperators/heureka/internal/app/service"
	"github.com/cloudoperators/heureka/internal/app/severity"
	"github.com/cloudoperators/heureka/internal/app/siem_alert"
	"github.com/cloudoperators/heureka/internal/app/support_group"
	"github.com/cloudoperators/heureka/internal/app/user"
	"github.com/cloudoperators/heureka/internal/entity"
)

type Heureka interface {
	component_instance.ComponentInstanceHandler
	component_version.ComponentVersionHandler
	component.ComponentHandler
	issue_match.IssueMatchHandler
	issue_repository.IssueRepositoryHandler
	issue_variant.IssueVariantHandler
	issue.IssueHandler
	scanner_run.ScannerRunHandler
	service.ServiceHandler
	severity.SeverityHandler
	support_group.SupportGroupHandler
	user.UserHandler
	remediation.RemediationHandler
	patch.PatchHandler
	comment.CommentHandler
	siem_alert.SIEMAlertHandler
	recommendation.RecommendationHandler

	// Cross-domain logic (implemented on *HeurekaApp).
	CreateRemediationFromInput(context.Context, remediation.RemediationCreateInput) (*entity.Remediation, error)
	UpdateRemediationFromInput(context.Context, remediation.RemediationUpdateInput) (*entity.Remediation, error)
	CreateSIEMAlertFromInput(context.Context, siem_alert.SIEMAlertInput) (siem_alert.SIEMAlertResult, error)

	Shutdown() error
}
