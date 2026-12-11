// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package e2e_test

import (
	"encoding/json"

	"github.com/cloudoperators/heureka/internal/api/graphql/graph/model"
	"github.com/cloudoperators/heureka/internal/database/mariadb"
	e2e_common "github.com/cloudoperators/heureka/internal/e2e/common"
	testentity "github.com/cloudoperators/heureka/internal/entity/test"
	"github.com/cloudoperators/heureka/internal/util"
	"github.com/sapcc/go-api-declarations/cadf"
	"github.com/sapcc/go-bits/audittools"

	"github.com/cloudoperators/heureka/internal/server"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gstruct"
)

const testUserId = 2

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
	testUser := testentity.NewFakeUserEntity()

	return e2e_common.QueryCreateUser(
		at.cfg.Port,
		e2e_common.User{
			UniqueUserID: testUser.UniqueUserID,
			Type:         testUser.Type,
			Name:         testUser.Name,
			Email:        testUser.Email,
		},
	)
}

func (at *auditTest) updateTestUserViaGraphqlApi(userId string) *model.User {
	updateTestUser := testentity.NewFakeUserEntity()

	return e2e_common.QueryUpdateUser(
		at.cfg.Port,
		e2e_common.User{
			Type: updateTestUser.Type,
			Name: updateTestUser.Name,
		},
		userId,
	)
}

func (at *auditTest) deleteTestUserViaGraphqlApi(userId string) {
	e2e_common.QueryDeleteUser(at.cfg.Port, userId)
}

func (at *auditTest) expectTestUserCreateEventPublishedByAuditor(tu *model.User) {
	events := at.mockAuditor.RecordedEvents()
	Expect(events).To(HaveLen(1))

	Expect(events[0]).To(MatchFields(IgnoreExtras, Fields{
		"Action":      Equal(cadf.CreateAction),
		"Outcome":     Equal(cadf.SuccessOutcome),
		"RequestPath": Equal("/query"),
		"Reason": Equal(cadf.Reason{
			ReasonType: "HTTP",
			ReasonCode: "200",
		}),
		"Target": MatchFields(IgnoreExtras, Fields{
			"Attachments": HaveExactElements(
				MatchFields(IgnoreExtras, Fields{
					"Name": Equal("Users"),
					"Content": WithTransform(parseAttachmentContent, MatchKeys(IgnoreExtras, Keys{
						"id":           BeNumerically("==", testUserId),
						"uniqueUserId": Equal(*tu.UniqueUserID),
						"type":         BeNumerically("==", tu.Type),
						"name":         Equal(*tu.Name),
						"email":        Equal(*tu.Email),
					})),
				}),
			),
		},
		),
	}))
}

func (at *auditTest) expectTestUserUpdateEventPublishedByAuditor(utu *model.User) {
	events := at.mockAuditor.RecordedEvents()
	Expect(events).To(HaveLen(1))

	Expect(events[0]).To(MatchFields(IgnoreExtras, Fields{
		"Action":      Equal(cadf.UpdateAction),
		"Outcome":     Equal(cadf.SuccessOutcome),
		"RequestPath": Equal("/query"),
		"Reason": Equal(cadf.Reason{
			ReasonType: "HTTP",
			ReasonCode: "200",
		}),
		"Target": MatchFields(IgnoreExtras, Fields{
			"Attachments": HaveExactElements(
				MatchFields(IgnoreExtras, Fields{
					"Name": Equal("Users"),
					"Content": WithTransform(parseAttachmentContent,
						SatisfyAll(
							MatchKeys(IgnoreExtras, Keys{
								"id":   BeNumerically("==", testUserId),
								"type": BeNumerically("==", utu.Type),
								"name": Equal(*utu.Name),
							}),
							Not(HaveKey("uniqueUserId")), // As we would like to have only updated fields
							Not(HaveKey("email")),
						)),
				}),
			),
		},
		),
	}))
}

func (at *auditTest) expectTestUserDeleteEventPublishedByAuditor(tu *model.User) {
	events := at.mockAuditor.RecordedEvents()
	Expect(events).To(HaveLen(1))

	Expect(events[0]).To(MatchFields(IgnoreExtras, Fields{
		"Action":      Equal(cadf.DeleteAction),
		"Outcome":     Equal(cadf.SuccessOutcome),
		"RequestPath": Equal("/query"),
		"Reason": Equal(cadf.Reason{
			ReasonType: "HTTP",
			ReasonCode: "200",
		}),
		"Target": MatchFields(IgnoreExtras, Fields{
			"Attachments": HaveExactElements(
				MatchFields(IgnoreExtras, Fields{
					"Name": Equal("Users"),
					"Content": WithTransform(parseAttachmentContent, MatchKeys(IgnoreExtras, Keys{
						"id":           BeNumerically("==", testUserId),
						"uniqueUserId": Equal(*tu.UniqueUserID),
						"type":         BeNumerically("==", tu.Type),
						"name":         Equal(*tu.Name),
						"email":        Equal(*tu.Email),
					})),
				}),
			),
		},
		),
	}))
}

func parseAttachmentContent(raw string) (map[string]any, error) {
	var m map[string]any

	err := json.Unmarshal([]byte(raw), &m)

	return m, err
}

var _ = Describe("Report audit events", Label("e2e", "Audit"), func() {
	var at *auditTest

	BeforeEach(func() {
		at = newAuditTest()
	})

	AfterEach(func() {
		at.tearDown()
	})

	When("checking user lifecycle", func() {
		Context("creating new user", func() {
			It("sends audit create event via auditor", func() {
				testUser := at.createTestUserViaGraphqlApi()
				at.expectTestUserCreateEventPublishedByAuditor(testUser)
			})
		})
		Context("updating user", func() {
			var testUser *model.User

			BeforeEach(func() {
				testUser = at.createTestUserViaGraphqlApi()
				at.mockAuditor.IgnoreEventsUntilNow()
			})

			It("sends audit update event via auditor", func() {
				updatedTestUser := at.updateTestUserViaGraphqlApi(testUser.ID)
				at.expectTestUserUpdateEventPublishedByAuditor(updatedTestUser)
			})
		})
		Context("deleting user", func() {
			var testUser *model.User

			BeforeEach(func() {
				testUser = at.createTestUserViaGraphqlApi()
				at.mockAuditor.IgnoreEventsUntilNow()
			})

			It("sends audit update event via auditor", func() {
				at.deleteTestUserViaGraphqlApi(testUser.ID)
				at.expectTestUserDeleteEventPublishedByAuditor(testUser)
			})
		})
	})
})
