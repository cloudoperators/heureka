// SPDX-FileCopyrightText: 2025 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package e2e_common

import (
	"github.com/cloudoperators/heureka/internal/server"
	"github.com/cloudoperators/heureka/internal/util"
)

func NewRunningServer(cfg util.Config) *server.Server {
	// Disable OpenFGA authorization for e2e specs. These tests seed rows
	// directly into the DB without writing OpenFGA permission tuples, so with
	// authz enabled list queries get restricted to a stale/empty set of
	// accessible IDs and return no rows (see openfga.NewAuthz vs NewNoAuthz,
	// selected on AuthzOpenFgaApiUrl in internal/openfga/interface.go). Every
	// e2e spec historically disabled authz per-BeforeEach; #1350 removed those
	// disablers on the (locally-true, CI-false) assumption that authz is off by
	// default, which broke CI where AUTHZ_FGA_API_URL is set. Centralize it here
	// so the whole suite is authz-agnostic in one place.
	cfg.AuthzOpenFgaApiUrl = ""

	s := server.NewServer(cfg)
	s.NonBlockingStart()
	s.GetApp().WaitPostMigrations()

	return s
}

func ServerTeardown(s *server.Server) {
	s.BlockingStop()
}
