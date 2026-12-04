// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package e2e_test

import (
	"github.com/cloudoperators/heureka/internal/api/graphql/graph/model"
	"github.com/cloudoperators/heureka/internal/database/mariadb"
	e2e_common "github.com/cloudoperators/heureka/internal/e2e/common"
	"github.com/cloudoperators/heureka/internal/entity"
	"github.com/cloudoperators/heureka/internal/util"
	"github.com/sapcc/go-api-declarations/cadf"
	"github.com/sapcc/go-bits/audittools"

	"github.com/cloudoperators/heureka/internal/server"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gstruct"
)

const (
	testUserUniqueUserId = "E0000010"
	testUserType         = entity.HumanUserType
	testUserName         = "Dummy User"
	testUserEmail        = "dummy.user@dev.null"
)

type auditTest struct {
	s           *server.Server
	cfg         util.Config
	db          *mariadb.SqlDatabase
	mockAuditor *audittools.MockAuditor
}

func newAuditTest() *auditTest {
	db := dbm.NewTestSchemaWithoutMigration()
	cfg := dbm.DbConfig()
	cfg.AuditRabbitmqEnable = true
	cfg.Port = e2e_common.GetRandomFreePort()
	s := e2e_common.NewRunningServer(cfg)
	a := s.GetApp().GetAuditorForTest()

	return &auditTest{s: s, cfg: cfg, db: db, mockAuditor: a}
}

func (at *auditTest) tearDown() {
	e2e_common.ServerTeardown(at.s)
	dbm.TestTearDown(at.db)
}

func (at *auditTest) createTestUserViaGraphqlApi() *model.User {
	testUser := e2e_common.User{
		UniqueUserID: testUserUniqueUserId,
		Type:         testUserType,
		Name:         testUserName,
		Email:        testUserEmail,
	}
	return e2e_common.QueryCreateUser(at.cfg.Port, testUser)
}

func (at *auditTest) expectTestUserEventPublishedByAuditor(tu *model.User) {
	events := at.mockAuditor.RecordedEvents()
	Expect(events).To(HaveLen(1))

	Expect(events[0]).To(MatchFields(IgnoreExtras, Fields{
		"Action":      Equal(cadf.CreateAction),
		"Outcome":     Equal("success"),
		"RequestPath": Equal("/query"),
		"Reason": Equal(cadf.Reason{
			ReasonType: "HTTP",
			ReasonCode: "201",
		}),
		"Target": MatchFields(IgnoreExtras, Fields{
			"name":         Equal(testUserName),
			"uniqueUserId": Equal(testUserUniqueUserId),
			"type":         Equal(testUserType),
			"email":        Equal(testUserEmail),
		}),
	}))
}

var _ = Describe("Report audit events", Label("e2e", "Audit"), func() {
	var at *auditTest

	BeforeEach(func() {
		at = newAuditTest()
	})

	AfterEach(func() {
		at.tearDown()
	})

	When("the database is empty", func() {
		Context("and creating new user", func() {
			It("sends audit event via auditor", func() {
				testUser := at.createTestUserViaGraphqlApi()
				at.expectTestUserEventPublishedByAuditor(testUser)
			})
		})
	})
})
