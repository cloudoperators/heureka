// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"

	"github.com/cloudoperators/heureka/internal/util"
	"github.com/sapcc/go-bits/audittools"
	"github.com/sirupsen/logrus"
)

func InitAuditTrail(ctx context.Context, cfg util.Config) (audittools.Auditor, error) {
	if cfg.AuditRabbitmqEnable == false {
		return audittools.NewNullAuditor(), nil
	}
	if cfg.AuditRabbitmqQueueName == "" {
		return audittools.NewMockAuditor(), nil
	}

	logrus.Debug("initializing audit trail...")

	return audittools.NewAuditor(ctx, audittools.AuditorOpts{
		EnvPrefix: "AUDIT_RABBITMQ",
		Observer: audittools.Observer{
			TypeURI: "/query",
			Name:    "heureka",
			ID:      audittools.GenerateUUID(),
		},
	})
}
