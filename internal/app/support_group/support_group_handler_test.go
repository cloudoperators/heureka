// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package support_group_test

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/event"
	sg "github.com/cloudoperators/heureka/internal/app/support_group"
	"github.com/cloudoperators/heureka/internal/database/mariadb"
	"github.com/cloudoperators/heureka/internal/entity"
	"github.com/cloudoperators/heureka/internal/entity/test"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/cloudoperators/heureka/internal/mocks"
	"github.com/cloudoperators/heureka/internal/openfga"
	"github.com/cloudoperators/heureka/internal/util"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	mock "github.com/stretchr/testify/mock"
)

func TestSupportGroupHandler(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Support Group Service Test Suite")
}

func expectPermissionDenied(err error) {
	Expect(err).ToNot(BeNil(), "an error should be thrown")

	var appErr *appErrors.Error
	Expect(errors.As(err, &appErr)).To(BeTrue(), "should be application error")
	Expect(appErr.Code).To(Equal(appErrors.PermissionDenied), "should be PermissionDenied error")
}

var (
	handlerContext common.HandlerContext
	cfg            *util.Config
)

var _ = BeforeSuite(func() {
	authEnabled := false
	cfg = common.GetTestConfig(authEnabled)
	enableLogs := false
	authz := openfga.NewAuthorizationHandler(cfg, enableLogs)
	handlerContext = common.HandlerContext{
		Cache: nil,
		Authz: authz,
	}
	handlerContext.Authz.RemoveAllRelations()
})

func getSupportGroupFilter() *entity.SupportGroupFilter {
	return &entity.SupportGroupFilter{
		Paginated: entity.Paginated{
			First: nil,
			After: nil,
		},
	}
}

var _ = Describe("When listing SupportGroups", Label("app", "ListSupportGroups"), func() {
	var (
		er                  event.EventRegistry
		db                  *mocks.MockDatabase
		supportGroupHandler sg.SupportGroupHandler
		ctx                 context.Context
		filter              *entity.SupportGroupFilter
		options             *entity.ListOptions
		order               []entity.Order
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		options = entity.NewListOptions()
		ctx = common.NewAdminContext()
		filter = getSupportGroupFilter()
		order = []entity.Order{}
		er = event.NewEventRegistry(db, handlerContext.Authz)
		handlerContext.DB = db
		handlerContext.EventReg = er
	})

	When("the list option does include the totalCount", func() {
		BeforeEach(func() {
			options.ShowTotalCount = true

			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
			db.On("GetSupportGroups", mock.Anything, filter, order).Return([]entity.SupportGroupResult{}, nil)
			db.On("CountSupportGroups", mock.Anything, filter).Return(int64(1337), nil)
		})

		It("shows the total count in the results", func() {
			supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
			res, err := supportGroupHandler.ListSupportGroups(ctx, filter, options)
			Expect(err).To(BeNil(), "no error should be thrown")
			Expect(*res.TotalCount).Should(BeEquivalentTo(int64(1337)), "return correct Totalcount")
		})
	})

	When("the list option does include the PageInfo", func() {
		BeforeEach(func() {
			options.ShowPageInfo = true
		})
		DescribeTable(
			"pagination information is correct",
			func(pageSize int, dbElements int, resElements int, hasNextPage bool) {
				filter.First = &pageSize

				var supportGroups []entity.SupportGroupResult

				for _, sg := range test.NNewFakeSupportGroupEntities(resElements) {
					cursor, _ := mariadb.EncodeCursor(mariadb.WithSupportGroup(order, sg))
					supportGroups = append(supportGroups, entity.SupportGroupResult{
						WithCursor:   entity.WithCursor{Value: cursor},
						SupportGroup: &sg,
					})
				}

				cursors := lo.Map(supportGroups, func(s entity.SupportGroupResult, _ int) string {
					return s.Value
				})

				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)

				var i int64 = 0
				for len(cursors) < dbElements {
					i++
					supportGroup := test.NewFakeSupportGroupEntity()
					c, _ := mariadb.EncodeCursor(
						mariadb.WithSupportGroup([]entity.Order{}, supportGroup),
					)
					cursors = append(cursors, c)
				}

				db.On("GetSupportGroups", mock.Anything, filter, order).Return(supportGroups, nil)
				db.On("GetAllSupportGroupCursors", mock.Anything, filter, order).Return(cursors, nil)

				supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
				res, err := supportGroupHandler.ListSupportGroups(ctx, filter, options)
				Expect(err).To(BeNil(), "no error should be thrown")
				Expect(
					*res.PageInfo.HasNextPage,
				).To(BeEquivalentTo(hasNextPage), "correct hasNextPage indicator")
				Expect(len(res.Elements)).To(BeEquivalentTo(resElements))
				Expect(
					len(res.PageInfo.Pages),
				).To(BeEquivalentTo(int(math.Ceil(float64(dbElements)/float64(pageSize)))), "correct  number of pages")
			},
			Entry("When  pageSize is 1 and the database was returning 2 elements", 1, 2, 1, true),
			Entry(
				"When  pageSize is 10 and the database was returning 9 elements",
				10,
				9,
				9,
				false,
			),
			Entry(
				"When  pageSize is 10 and the database was returning 11 elements",
				10,
				11,
				10,
				true,
			),
		)
	})

	Context("when authz is enabled", func() {
		BeforeEach(func() {
			authEnabled := true
			cfg = common.GetTestConfig(authEnabled)
			enableLogs := false
			handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
		})

		AfterEach(func() {
			authEnabled := false
			cfg = common.GetTestConfig(authEnabled)
			enableLogs := false
			handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
		})

		Context("and the user has no access to any support groups", func() {
			BeforeEach(func() {
				sgIds := int64(-1)
				filter.Id = []*int64{&sgIds}

				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
				db.On("GetSupportGroups", mock.Anything, filter, []entity.Order{}).
					Return([]entity.SupportGroupResult{}, nil)
			})

			It("should return no support groups", func() {
				supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
				res, err := supportGroupHandler.ListSupportGroups(ctx, filter, options)
				Expect(err).To(BeNil(), "no error should be thrown")
				Expect(len(res.Elements)).Should(BeEquivalentTo(0), "return 0 results")
			})
		})

		Context("and the filter includes a support group Id that the user has access to", func() {
			var supportGroup entity.SupportGroup

			BeforeEach(func() {
				userId := int64(123)
				systemUserId := int64(1)
				supportGroup = test.NewFakeSupportGroupEntity()
				filter.Id = []*int64{&supportGroup.Id}

				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
				db.On("GetSupportGroups", mock.Anything, filter, []entity.Order{}).
					Return([]entity.SupportGroupResult{{SupportGroup: &supportGroup}}, nil)

				relations := []openfga.RelationInput{
					{ // create support group
						UserType:   openfga.TypeRole,
						UserId:     openfga.UserIdFromInt(systemUserId),
						Relation:   openfga.RelRole,
						ObjectType: openfga.TypeSupportGroup,
						ObjectId:   openfga.ObjectIdFromInt(supportGroup.Id),
					},
					{ // link user to support group
						UserType:   openfga.TypeUser,
						UserId:     openfga.UserIdFromInt(userId),
						Relation:   openfga.RelMember,
						ObjectType: openfga.TypeSupportGroup,
						ObjectId:   openfga.ObjectIdFromInt(supportGroup.Id),
					},
				}

				err := handlerContext.Authz.AddRelationBulk(relations)
				Expect(err).To(BeNil(), "no error should be thrown when adding relations")
			})

			It("should return the expected support groups in the result", func() {
				supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
				res, err := supportGroupHandler.ListSupportGroups(ctx, filter, options)
				Expect(err).To(BeNil(), "no error should be thrown")
				Expect(len(res.Elements)).Should(BeEquivalentTo(1), "return 1 result")
				Expect(
					res.Elements[0].CCRN,
				).To(BeEquivalentTo(supportGroup.CCRN))
				// check that the returned support group is the expected one
			})
		})
	})
})

var _ = Describe("When creating SupportGroup", Label("app", "CreateSupportGroup"), func() {
	var (
		er                  event.EventRegistry
		db                  *mocks.MockDatabase
		supportGroupHandler sg.SupportGroupHandler
		supportGroup        entity.SupportGroup
		filter              *entity.SupportGroupFilter
		r                   openfga.RelationInput
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		supportGroup = test.NewFakeSupportGroupEntity()

		handlerContext.Authz.RemoveAllRelations()

		first := 10
		after := ""
		filter = &entity.SupportGroupFilter{
			Paginated: entity.Paginated{
				First: &first,
				After: &after,
			},
		}

		er = event.NewEventRegistry(db, handlerContext.Authz)
		handlerContext.DB = db
		handlerContext.EventReg = er
	})

	It("creates supportGroup", func() {
		filter.CCRN = []*string{&supportGroup.CCRN}

		db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
		db.On("CreateSupportGroup", &supportGroup).Return(&supportGroup, nil)

		supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
		newSupportGroup, err := supportGroupHandler.CreateSupportGroup(
			common.NewAdminContext(),
			&supportGroup,
		)
		Expect(err).To(BeNil(), "no error should be thrown")
		Expect(newSupportGroup.Id).NotTo(BeEquivalentTo(0))
		By("setting fields", func() {
			Expect(newSupportGroup.CCRN).To(BeEquivalentTo(supportGroup.CCRN))
		})
	})

	Context("when authz is enabled", func() {
		BeforeEach(func() {
			authEnabled := true
			cfg = common.GetTestConfig(authEnabled)
			enableLogs := false
			handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
		})

		AfterEach(func() {
			// Reset authz to disabled after finishing tests
			authEnabled := false
			cfg = common.GetTestConfig(authEnabled)
			enableLogs := false
			handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
		})

		Context("when handling a CreateComponentInstanceEvent", func() {
			Context("when new component instance is created", func() {
				It("should add user resource relationship tuple in openfga", func() {
					sgFake := test.NewFakeSupportGroupEntity()
					createEvent := &sg.CreateSupportGroupEvent{
						SupportGroup: &sgFake,
					}

					r = openfga.RelationInput{
						UserType:   "role",
						UserId:     openfga.UserId(openfga.SystemRoleId),
						ObjectId:   "",
						ObjectType: "support_group",
						Relation:   "role",
					}

					// Use type assertion to convert a CreateServiceEvent into an Event
					var event event.Event = createEvent

					r.ObjectId = openfga.ObjectIdFromInt(createEvent.SupportGroup.Id)

					// Simulate event
					sg.OnSupportGroupCreateAuthz(db, event, handlerContext.Authz)

					ok, err := handlerContext.Authz.CheckPermission(r)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(ok).To(BeTrue(), "permission should be granted")
				})
			})
		})

		Context("and checking write permission for CreateSupportGroup", func() {
			It("denies creation when the user lacks admin permission on the system role", func() {
				userId := int64(9101)
				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)

				supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
				newSg := test.NewFakeSupportGroupEntity()
				_, err := supportGroupHandler.CreateSupportGroup(common.NewAdminContext(), &newSg)

				expectPermissionDenied(err)
			})

			It("allows creation when the user has admin permission on the system role", func() {
				userId := int64(9101)
				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)

				err := handlerContext.Authz.AddRelation(openfga.RelationInput{
					UserType:   openfga.TypeUser,
					UserId:     openfga.UserIdFromInt(userId),
					Relation:   openfga.RelAdmin,
					ObjectType: openfga.TypeRole,
					ObjectId:   openfga.SystemRoleId,
				})
				Expect(err).To(BeNil(), "no error should be thrown when adding relation")

				newSg := test.NewFakeSupportGroupEntity()
				filter.CCRN = []*string{&newSg.CCRN}
				db.On("CreateSupportGroup", &newSg).Return(&newSg, nil)

				supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
				newSupportGroup, err := supportGroupHandler.CreateSupportGroup(common.NewAdminContext(), &newSg)
				Expect(err).To(BeNil(), "no error should be thrown")
				Expect(newSupportGroup).NotTo(BeNil(), "supportGroup should be returned")
			})
		})
	})
})

var _ = Describe("When updating SupportGroup", Label("app", "UpdateSupportGroup"), func() {
	var (
		er                  event.EventRegistry
		db                  *mocks.MockDatabase
		supportGroupHandler sg.SupportGroupHandler
		supportGroup        entity.SupportGroupResult
		filter              *entity.SupportGroupFilter
		order               []entity.Order
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		supportGroup = test.NewFakeSupportGroupResult()
		first := 10
		after := ""
		order = []entity.Order{}
		filter = &entity.SupportGroupFilter{
			Paginated: entity.Paginated{
				First: &first,
				After: &after,
			},
		}
		er = event.NewEventRegistry(db, handlerContext.Authz)
		handlerContext.DB = db
		handlerContext.EventReg = er
	})

	It("updates supportGroup", func() {
		db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
		db.On("UpdateSupportGroup", supportGroup.SupportGroup).Return(nil)

		supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
		supportGroup.CCRN = "Team Alone"
		filter.Id = []*int64{&supportGroup.Id}
		db.On("GetSupportGroups", mock.Anything, filter, order).
			Return([]entity.SupportGroupResult{supportGroup}, nil)
		updatedSupportGroup, err := supportGroupHandler.UpdateSupportGroup(
			common.NewAdminContext(),
			supportGroup.SupportGroup,
		)
		Expect(err).To(BeNil(), "no error should be thrown")
		By("setting fields", func() {
			Expect(updatedSupportGroup.CCRN).To(BeEquivalentTo(supportGroup.CCRN))
		})
	})

	Context("when authz is enabled", func() {
		BeforeEach(func() {
			authEnabled := true
			cfg = common.GetTestConfig(authEnabled)
			enableLogs := false
			handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
			handlerContext.Authz.RemoveAllRelations()
		})

		AfterEach(func() {
			authEnabled := false
			cfg = common.GetTestConfig(authEnabled)
			enableLogs := false
			handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
		})

		It("denies the update when the user lacks can_write permission on the support group", func() {
			userId := int64(9102)
			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)

			supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
			_, err := supportGroupHandler.UpdateSupportGroup(common.NewAdminContext(), supportGroup.SupportGroup)

			expectPermissionDenied(err)
		})

		It("allows the update when the user has can_write permission on the support group", func() {
			userId := int64(9102)
			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)
			db.On("UpdateSupportGroup", supportGroup.SupportGroup).Return(nil)

			// can_write is derived from admin from role; seed both required tuples
			err := handlerContext.Authz.AddRelationBulk([]openfga.RelationInput{
				{
					UserType:   openfga.TypeUser,
					UserId:     openfga.UserIdFromInt(userId),
					Relation:   openfga.RelAdmin,
					ObjectType: openfga.TypeRole,
					ObjectId:   openfga.SystemRoleId,
				},
				{
					UserType:   openfga.TypeRole,
					UserId:     openfga.UserId(openfga.SystemRoleId),
					Relation:   openfga.RelRole,
					ObjectType: openfga.TypeSupportGroup,
					ObjectId:   openfga.ObjectIdFromInt(supportGroup.Id),
				},
			})
			Expect(err).To(BeNil(), "no error should be thrown when adding relation")

			filter.Id = []*int64{&supportGroup.Id}
			db.On("GetSupportGroups", mock.Anything, filter, order).Return([]entity.SupportGroupResult{supportGroup}, nil)

			supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
			updatedSupportGroup, err := supportGroupHandler.UpdateSupportGroup(common.NewAdminContext(), supportGroup.SupportGroup)
			Expect(err).To(BeNil(), "no error should be thrown")
			Expect(updatedSupportGroup).NotTo(BeNil(), "supportGroup should be returned")
		})
	})
})

var _ = Describe("When deleting SupportGroup", Label("app", "DeleteSupportGroup"), func() {
	var (
		er                  event.EventRegistry
		db                  *mocks.MockDatabase
		supportGroupHandler sg.SupportGroupHandler
		id                  int64
		ctx                 context.Context
		filter              *entity.SupportGroupFilter
		order               []entity.Order
		listOptions         *entity.ListOptions
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		listOptions = entity.NewListOptions()

		handlerContext.Authz.RemoveAllRelations()

		id = 1
		first := 10
		after := ""
		order = []entity.Order{}
		filter = &entity.SupportGroupFilter{
			Paginated: entity.Paginated{
				First: &first,
				After: &after,
			},
		}
		ctx = common.NewAdminContext()
		er = event.NewEventRegistry(db, handlerContext.Authz)
		handlerContext.DB = db
		handlerContext.EventReg = er
	})

	It("deletes supportGroup", func() {
		db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
		db.On("DeleteSupportGroup", id, mock.Anything).Return(nil)

		supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)

		db.On("GetSupportGroups", mock.Anything, filter, order).Return([]entity.SupportGroupResult{}, nil)

		err := supportGroupHandler.DeleteSupportGroup(common.NewAdminContext(), id)
		Expect(err).To(BeNil(), "no error should be thrown")

		filter.Id = []*int64{&id}
		supportGroups, err := supportGroupHandler.ListSupportGroups(ctx, filter, listOptions)
		Expect(err).To(BeNil(), "no error should be thrown")
		Expect(supportGroups.Elements).To(BeEmpty(), "no error should be thrown")
	})

	Context("when authz is enabled", func() {
		BeforeEach(func() {
			authEnabled := true
			cfg = common.GetTestConfig(authEnabled)
			enableLogs := false
			handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
		})

		AfterEach(func() {
			// Reset authz to disabled after finishing tests
			authEnabled := false
			cfg = common.GetTestConfig(authEnabled)
			enableLogs := false
			handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
		})

		Context("when handling a DeleteSupportGroupEvent", func() {
			Context("when new support group is deleted", func() {
				It("should delete tuples related to that support group in openfga", func() {
					// Test OnSupportGroupDeleteAuthz against all possible relations
					sgFake := test.NewFakeSupportGroupEntity()
					deleteEvent := &sg.DeleteSupportGroupEvent{
						SupportGroupID: sgFake.Id,
					}
					objectId := openfga.ObjectIdFromInt(deleteEvent.SupportGroupID)
					userId := openfga.UserIdFromInt(deleteEvent.SupportGroupID)

					relations := []openfga.RelationInput{
						{ // user - support_group
							UserType:   openfga.TypeUser,
							UserId:     openfga.IDUser,
							ObjectId:   objectId,
							ObjectType: openfga.TypeSupportGroup,
							Relation:   openfga.RelMember,
						},
						{ // support_group - support_group
							UserType:   openfga.TypeSupportGroup,
							UserId:     userId,
							ObjectId:   objectId,
							ObjectType: openfga.TypeSupportGroup,
							Relation:   openfga.RelSupportGroup,
						},
						{ // role - support_group
							UserType:   openfga.TypeRole,
							UserId:     openfga.IDRole,
							ObjectId:   objectId,
							ObjectType: openfga.TypeSupportGroup,
							Relation:   openfga.RelRole,
						},
						{ // support_group - service
							UserType:   openfga.TypeSupportGroup,
							UserId:     userId,
							ObjectId:   openfga.IDService,
							ObjectType: openfga.TypeService,
							Relation:   openfga.RelSupportGroup,
						},
					}

					handlerContext.Authz.AddRelationBulk(relations)

					// get the number of relations before deletion
					relCountBefore := 0

					for _, r := range relations {
						relations, err := handlerContext.Authz.ListRelations(r)
						Expect(err).To(BeNil(), "no error should be thrown")

						relCountBefore += len(relations)
					}

					Expect(
						relCountBefore,
					).To(Equal(len(relations)), "all relations should exist before deletion")

					// check that relations were created
					for _, r := range relations {
						ok, err := handlerContext.Authz.CheckPermission(r)
						Expect(err).To(BeNil(), "no error should be thrown")
						Expect(ok).To(BeTrue(), "permission should be granted")
					}

					var event event.Event = deleteEvent
					// Simulate event
					sg.OnSupportGroupDeleteAuthz(db, event, handlerContext.Authz)

					// get the number of relations after deletion
					relCountAfter := 0

					for _, r := range relations {
						relations, err := handlerContext.Authz.ListRelations(r)
						Expect(err).To(BeNil(), "no error should be thrown")

						relCountAfter += len(relations)
					}

					Expect(
						relCountAfter < relCountBefore,
					).To(BeTrue(), "less relations after deletion")
					Expect(
						relCountAfter,
					).To(BeEquivalentTo(0), "no relations should exist after deletion")

					// verify that relations were deleted
					for _, r := range relations {
						ok, err := handlerContext.Authz.CheckPermission(r)
						Expect(err).To(BeNil(), "no error should be thrown")
						Expect(ok).To(BeFalse(), "permission should NOT be granted")
					}
				})
			})
		})

		Context("and checking write permission for DeleteSupportGroup", func() {
			It("denies deletion when the user lacks can_write permission on the support group", func() {
				userId := int64(9103)
				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)

				supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
				err := supportGroupHandler.DeleteSupportGroup(common.NewAdminContext(), id)

				expectPermissionDenied(err)
			})

			It("allows deletion when the user has can_write permission on the support group", func() {
				userId := int64(9103)
				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)
				db.On("DeleteSupportGroup", id, mock.Anything).Return(nil)

				// can_write is derived from admin from role; seed both required tuples
				err := handlerContext.Authz.AddRelationBulk([]openfga.RelationInput{
					{
						UserType:   openfga.TypeUser,
						UserId:     openfga.UserIdFromInt(userId),
						Relation:   openfga.RelAdmin,
						ObjectType: openfga.TypeRole,
						ObjectId:   openfga.SystemRoleId,
					},
					{
						UserType:   openfga.TypeRole,
						UserId:     openfga.UserId(openfga.SystemRoleId),
						Relation:   openfga.RelRole,
						ObjectType: openfga.TypeSupportGroup,
						ObjectId:   openfga.ObjectIdFromInt(id),
					},
				})
				Expect(err).To(BeNil(), "no error should be thrown when adding relation")

				supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
				err = supportGroupHandler.DeleteSupportGroup(common.NewAdminContext(), id)
				Expect(err).To(BeNil(), "no error should be thrown")
			})
		})
	})
})

var _ = Describe(
	"When modifying relationship of Service and SupportGroup",
	Label("app", "ServiceSupportGroupRelationship"),
	func() {
		var (
			er                  event.EventRegistry
			db                  *mocks.MockDatabase
			supportGroupHandler sg.SupportGroupHandler
			service             entity.Service
			supportGroup        entity.SupportGroupResult
			filter              *entity.SupportGroupFilter
			order               []entity.Order
			ctx                 context.Context
		)

		BeforeEach(func() {
			db = mocks.NewMockDatabase(GinkgoT())
			service = test.NewFakeServiceEntity()
			supportGroup = test.NewFakeSupportGroupResult()
			order = []entity.Order{}
			first := 10
			after := ""
			filter = &entity.SupportGroupFilter{
				Paginated: entity.Paginated{
					First: &first,
					After: &after,
				},
				Id: []*int64{&supportGroup.Id},
			}
			er = event.NewEventRegistry(db, handlerContext.Authz)
			handlerContext.DB = db
			handlerContext.EventReg = er
			ctx = common.NewAdminContext()
		})

		It("adds service to supportGroup", func() {
			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
			db.On("AddServiceToSupportGroup", supportGroup.Id, service.Id).Return(nil)
			db.On("GetSupportGroups", mock.Anything, filter, order).
				Return([]entity.SupportGroupResult{supportGroup}, nil)

			supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
			supportGroup, err := supportGroupHandler.AddServiceToSupportGroup(
				ctx,
				supportGroup.Id,
				service.Id,
			)
			Expect(err).To(BeNil(), "no error should be thrown")
			Expect(supportGroup).NotTo(BeNil(), "supportGroup should be returned")
		})

		It("removes service from supportGroup", func() {
			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
			db.On("RemoveServiceFromSupportGroup", supportGroup.Id, service.Id).Return(nil)
			db.On("GetSupportGroups", mock.Anything, filter, order).
				Return([]entity.SupportGroupResult{supportGroup}, nil)

			supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
			supportGroup, err := supportGroupHandler.RemoveServiceFromSupportGroup(
				ctx,
				supportGroup.Id,
				service.Id,
			)
			Expect(err).To(BeNil(), "no error should be thrown")
			Expect(supportGroup).NotTo(BeNil(), "supportGroup should be returned")
		})

		Context("when authz is enabled", func() {
			BeforeEach(func() {
				authEnabled := true
				cfg = common.GetTestConfig(authEnabled)
				enableLogs := false
				handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
			})

			AfterEach(func() {
				// Reset authz to disabled after finishing tests
				authEnabled := false
				cfg = common.GetTestConfig(authEnabled)
				enableLogs := false
				handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
			})

			Context("when handling an AddServiceToSupportGroupEvent", func() {
				It("should add the service-supportGroup relation tuple in openfga", func() {
					sgFake := test.NewFakeSupportGroupResult()
					serviceFake := test.NewFakeServiceEntity()
					addEvent := &sg.AddServiceToSupportGroupEvent{
						SupportGroupID: sgFake.Id,
						ServiceID:      serviceFake.Id,
					}
					supportGroupId := openfga.UserIdFromInt(addEvent.SupportGroupID)
					serviceId := openfga.ObjectIdFromInt(addEvent.ServiceID)

					rel := openfga.RelationInput{
						UserType:   openfga.TypeSupportGroup,
						UserId:     supportGroupId,
						ObjectType: openfga.TypeService,
						ObjectId:   serviceId,
						Relation:   openfga.RelSupportGroup,
					}

					var event event.Event = addEvent
					sg.OnAddServiceToSupportGroup(db, event, handlerContext.Authz)

					remaining, err := handlerContext.Authz.ListRelations(rel)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(remaining).NotTo(BeEmpty(), "relation should exist after addition")
				})
			})

			Context("when handling a RemoveServiceFromSupportGroupEvent", func() {
				It("should remove the service-supportGroup relation tuple in openfga", func() {
					sgFake := test.NewFakeSupportGroupResult()
					serviceFake := test.NewFakeServiceEntity()
					removeEvent := &sg.RemoveServiceFromSupportGroupEvent{
						SupportGroupID: sgFake.Id,
						ServiceID:      serviceFake.Id,
					}
					supportGroupId := openfga.UserIdFromInt(removeEvent.SupportGroupID)
					serviceId := openfga.ObjectIdFromInt(removeEvent.ServiceID)

					rel := openfga.RelationInput{
						UserType:   openfga.TypeSupportGroup,
						UserId:     supportGroupId,
						ObjectType: openfga.TypeService,
						ObjectId:   serviceId,
						Relation:   openfga.TypeSupportGroup,
					}

					handlerContext.Authz.AddRelationBulk([]openfga.RelationInput{rel})

					var event event.Event = removeEvent
					sg.OnRemoveServiceFromSupportGroup(db, event, handlerContext.Authz)

					remaining, err := handlerContext.Authz.ListRelations(rel)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(remaining).To(BeEmpty(), "relation should not exist after removal")
				})
			})
		})

		Context("and checking write permission for AddServiceToSupportGroup/RemoveServiceFromSupportGroup", func() {
			BeforeEach(func() {
				authEnabled := true
				authCfg := common.GetTestConfig(authEnabled)
				enableLogs := false
				handlerContext.Authz = openfga.NewAuthorizationHandler(authCfg, enableLogs)
				handlerContext.Authz.RemoveAllRelations()
			})

			AfterEach(func() {
				authEnabled := false
				authCfg := common.GetTestConfig(authEnabled)
				enableLogs := false
				handlerContext.Authz = openfga.NewAuthorizationHandler(authCfg, enableLogs)
			})

			It("denies adding a service when the user lacks can_write permission on the support group", func() {
				userId := int64(9104)
				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)

				supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
				_, err := supportGroupHandler.AddServiceToSupportGroup(ctx, supportGroup.Id, service.Id)

				expectPermissionDenied(err)
			})

			It("allows adding a service when the user has can_write permission on the support group", func() {
				userId := int64(9104)
				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)
				db.On("AddServiceToSupportGroup", supportGroup.Id, service.Id).Return(nil)
				db.On("GetSupportGroups", mock.Anything, filter, order).Return([]entity.SupportGroupResult{supportGroup}, nil)

				// can_write is derived from admin from role; seed both required tuples
				err := handlerContext.Authz.AddRelationBulk([]openfga.RelationInput{
					{
						UserType:   openfga.TypeUser,
						UserId:     openfga.UserIdFromInt(userId),
						Relation:   openfga.RelAdmin,
						ObjectType: openfga.TypeRole,
						ObjectId:   openfga.SystemRoleId,
					},
					{
						UserType:   openfga.TypeRole,
						UserId:     openfga.UserId(openfga.SystemRoleId),
						Relation:   openfga.RelRole,
						ObjectType: openfga.TypeSupportGroup,
						ObjectId:   openfga.ObjectIdFromInt(supportGroup.Id),
					},
				})
				Expect(err).To(BeNil(), "no error should be thrown when adding relation")

				supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
				result, err := supportGroupHandler.AddServiceToSupportGroup(ctx, supportGroup.Id, service.Id)
				Expect(err).To(BeNil(), "no error should be thrown")
				Expect(result).NotTo(BeNil(), "supportGroup should be returned")
			})

			It("denies removing a service when the user lacks can_write permission on the support group", func() {
				userId := int64(9105)
				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)

				supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
				_, err := supportGroupHandler.RemoveServiceFromSupportGroup(ctx, supportGroup.Id, service.Id)

				expectPermissionDenied(err)
			})

			It("allows removing a service when the user has can_write permission on the support group", func() {
				userId := int64(9105)
				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)
				db.On("RemoveServiceFromSupportGroup", supportGroup.Id, service.Id).Return(nil)
				db.On("GetSupportGroups", mock.Anything, filter, order).Return([]entity.SupportGroupResult{supportGroup}, nil)

				// can_write is derived from admin from role; seed both required tuples
				err := handlerContext.Authz.AddRelationBulk([]openfga.RelationInput{
					{
						UserType:   openfga.TypeUser,
						UserId:     openfga.UserIdFromInt(userId),
						Relation:   openfga.RelAdmin,
						ObjectType: openfga.TypeRole,
						ObjectId:   openfga.SystemRoleId,
					},
					{
						UserType:   openfga.TypeRole,
						UserId:     openfga.UserId(openfga.SystemRoleId),
						Relation:   openfga.RelRole,
						ObjectType: openfga.TypeSupportGroup,
						ObjectId:   openfga.ObjectIdFromInt(supportGroup.Id),
					},
				})
				Expect(err).To(BeNil(), "no error should be thrown when adding relation")

				supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
				result, err := supportGroupHandler.RemoveServiceFromSupportGroup(ctx, supportGroup.Id, service.Id)
				Expect(err).To(BeNil(), "no error should be thrown")
				Expect(result).NotTo(BeNil(), "supportGroup should be returned")
			})
		})
	},
)

var _ = Describe(
	"When modifying relationship of User and SupportGroup",
	Label("app", "UserSupportGroupRelationship"),
	func() {
		var (
			er                  event.EventRegistry
			db                  *mocks.MockDatabase
			supportGroupHandler sg.SupportGroupHandler
			user                entity.User
			supportGroup        entity.SupportGroupResult
			filter              *entity.SupportGroupFilter
			order               []entity.Order
			ctx                 context.Context
		)

		BeforeEach(func() {
			db = mocks.NewMockDatabase(GinkgoT())
			user = test.NewFakeUserEntity()
			supportGroup = test.NewFakeSupportGroupResult()
			first := 10
			after := ""
			order = []entity.Order{}
			filter = &entity.SupportGroupFilter{
				Paginated: entity.Paginated{
					First: &first,
					After: &after,
				},
				Id: []*int64{&supportGroup.Id},
			}
			ctx = common.NewAdminContext()
			er = event.NewEventRegistry(db, handlerContext.Authz)
			handlerContext.DB = db
			handlerContext.EventReg = er
		})

		It("adds user to supportGroup", func() {
			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
			db.On("AddUserToSupportGroup", supportGroup.Id, user.Id).Return(nil)
			db.On("GetSupportGroups", mock.Anything, filter, order).
				Return([]entity.SupportGroupResult{supportGroup}, nil)

			supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
			supportGroup, err := supportGroupHandler.AddUserToSupportGroup(
				ctx,
				supportGroup.Id,
				user.Id,
			)
			Expect(err).To(BeNil(), "no error should be thrown")
			Expect(supportGroup).NotTo(BeNil(), "supportGroup should be returned")
		})

		It("removes user from supportGroup", func() {
			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
			db.On("RemoveUserFromSupportGroup", supportGroup.Id, user.Id).Return(nil)
			db.On("GetSupportGroups", mock.Anything, filter, order).
				Return([]entity.SupportGroupResult{supportGroup}, nil)

			supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
			supportGroup, err := supportGroupHandler.RemoveUserFromSupportGroup(
				ctx,
				supportGroup.Id,
				user.Id,
			)
			Expect(err).To(BeNil(), "no error should be thrown")
			Expect(supportGroup).NotTo(BeNil(), "supportGroup should be returned")
		})

		Context("when authz is enabled", func() {
			BeforeEach(func() {
				authEnabled := true
				cfg = common.GetTestConfig(authEnabled)
				enableLogs := false
				handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
			})

			AfterEach(func() {
				// Reset authz to disabled after finishing tests
				authEnabled := false
				cfg = common.GetTestConfig(authEnabled)
				enableLogs := false
				handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
			})

			Context("when handling an AddUserToSupportGroupEvent", func() {
				It("should add the user-supportGroup relation tuple in openfga", func() {
					sgFake := test.NewFakeSupportGroupResult()
					userFake := test.NewFakeUserEntity()
					addEvent := &sg.AddUserToSupportGroupEvent{
						SupportGroupID: sgFake.Id,
						UserID:         userFake.Id,
					}
					supportGroupId := openfga.ObjectIdFromInt(addEvent.SupportGroupID)
					userId := openfga.UserIdFromInt(addEvent.UserID)

					rel := openfga.RelationInput{
						UserType:   openfga.TypeUser,
						UserId:     userId,
						ObjectType: openfga.TypeSupportGroup,
						ObjectId:   supportGroupId,
						Relation:   openfga.RelMember,
					}

					var event event.Event = addEvent
					sg.OnAddUserToSupportGroup(db, event, handlerContext.Authz)

					remaining, err := handlerContext.Authz.ListRelations(rel)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(remaining).NotTo(BeEmpty(), "relation should exist after addition")
				})
			})

			Context("when handling a RemoveUserFromSupportGroupEvent", func() {
				It("should remove the user-supportGroup relation tuple in openfga", func() {
					sgFake := test.NewFakeSupportGroupResult()
					userFake := test.NewFakeUserEntity()
					removeEvent := &sg.RemoveUserFromSupportGroupEvent{
						SupportGroupID: sgFake.Id,
						UserID:         userFake.Id,
					}
					supportGroupId := openfga.ObjectIdFromInt(removeEvent.SupportGroupID)
					userId := openfga.UserIdFromInt(removeEvent.UserID)

					rel := openfga.RelationInput{
						UserType:   openfga.TypeUser,
						UserId:     userId,
						ObjectType: openfga.TypeSupportGroup,
						ObjectId:   supportGroupId,
						Relation:   openfga.RelMember,
					}
					// Bulk add instead of single add
					handlerContext.Authz.AddRelationBulk([]openfga.RelationInput{rel})

					var event event.Event = removeEvent
					sg.OnRemoveUserFromSupportGroup(db, event, handlerContext.Authz)

					remaining, err := handlerContext.Authz.ListRelations(rel)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(remaining).To(BeEmpty(), "relation should not exist after removal")
				})
			})
		})

		Context("and checking write permission for AddUserToSupportGroup/RemoveUserFromSupportGroup", func() {
			BeforeEach(func() {
				authEnabled := true
				authCfg := common.GetTestConfig(authEnabled)
				enableLogs := false
				handlerContext.Authz = openfga.NewAuthorizationHandler(authCfg, enableLogs)
				handlerContext.Authz.RemoveAllRelations()
			})

			AfterEach(func() {
				authEnabled := false
				authCfg := common.GetTestConfig(authEnabled)
				enableLogs := false
				handlerContext.Authz = openfga.NewAuthorizationHandler(authCfg, enableLogs)
			})

			It("denies adding a user when the user lacks can_write permission on the support group", func() {
				userId := int64(9106)
				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)

				supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
				_, err := supportGroupHandler.AddUserToSupportGroup(ctx, supportGroup.Id, user.Id)

				expectPermissionDenied(err)
			})

			It("allows adding a user when the user has can_write permission on the support group", func() {
				userId := int64(9106)
				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)
				db.On("AddUserToSupportGroup", supportGroup.Id, user.Id).Return(nil)
				db.On("GetSupportGroups", mock.Anything, filter, order).Return([]entity.SupportGroupResult{supportGroup}, nil)

				// can_write is derived from admin from role; seed both required tuples
				err := handlerContext.Authz.AddRelationBulk([]openfga.RelationInput{
					{
						UserType:   openfga.TypeUser,
						UserId:     openfga.UserIdFromInt(userId),
						Relation:   openfga.RelAdmin,
						ObjectType: openfga.TypeRole,
						ObjectId:   openfga.SystemRoleId,
					},
					{
						UserType:   openfga.TypeRole,
						UserId:     openfga.UserId(openfga.SystemRoleId),
						Relation:   openfga.RelRole,
						ObjectType: openfga.TypeSupportGroup,
						ObjectId:   openfga.ObjectIdFromInt(supportGroup.Id),
					},
				})
				Expect(err).To(BeNil(), "no error should be thrown when adding relation")

				supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
				result, err := supportGroupHandler.AddUserToSupportGroup(ctx, supportGroup.Id, user.Id)
				Expect(err).To(BeNil(), "no error should be thrown")
				Expect(result).NotTo(BeNil(), "supportGroup should be returned")
			})

			It("denies removing a user when the user lacks can_write permission on the support group", func() {
				userId := int64(9107)
				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)

				supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
				_, err := supportGroupHandler.RemoveUserFromSupportGroup(ctx, supportGroup.Id, user.Id)

				expectPermissionDenied(err)
			})

			It("allows removing a user when the user has can_write permission on the support group", func() {
				userId := int64(9107)
				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)
				db.On("RemoveUserFromSupportGroup", supportGroup.Id, user.Id).Return(nil)
				db.On("GetSupportGroups", mock.Anything, filter, order).Return([]entity.SupportGroupResult{supportGroup}, nil)

				// can_write is derived from admin from role; seed both required tuples
				err := handlerContext.Authz.AddRelationBulk([]openfga.RelationInput{
					{
						UserType:   openfga.TypeUser,
						UserId:     openfga.UserIdFromInt(userId),
						Relation:   openfga.RelAdmin,
						ObjectType: openfga.TypeRole,
						ObjectId:   openfga.SystemRoleId,
					},
					{
						UserType:   openfga.TypeRole,
						UserId:     openfga.UserId(openfga.SystemRoleId),
						Relation:   openfga.RelRole,
						ObjectType: openfga.TypeSupportGroup,
						ObjectId:   openfga.ObjectIdFromInt(supportGroup.Id),
					},
				})
				Expect(err).To(BeNil(), "no error should be thrown when adding relation")

				supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
				result, err := supportGroupHandler.RemoveUserFromSupportGroup(ctx, supportGroup.Id, user.Id)
				Expect(err).To(BeNil(), "no error should be thrown")
				Expect(result).NotTo(BeNil(), "supportGroup should be returned")
			})
		})
	},
)

var _ = Describe("When listing supportGroupCcrns", Label("app", "ListSupportGroupCcrns"), func() {
	var (
		er                  event.EventRegistry
		db                  *mocks.MockDatabase
		supportGroupHandler sg.SupportGroupHandler
		filter              *entity.SupportGroupFilter
		options             *entity.ListOptions
		ccrn                string
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		options = entity.NewListOptions()
		filter = getSupportGroupFilter()
		ccrn = "src"
		er = event.NewEventRegistry(db, handlerContext.Authz)
		handlerContext.DB = db
		handlerContext.EventReg = er
	})

	When("no filters are used", func() {
		BeforeEach(func() {
			db.On("GetSupportGroupCcrns", mock.Anything, filter).Return([]string{}, nil)
		})

		It("it return the results", func() {
			supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
			res, err := supportGroupHandler.ListSupportGroupCcrns(context.Background(), filter, options)
			Expect(err).To(BeNil(), "no error should be thrown")
			Expect(res).Should(BeEmpty(), "return correct result")
		})
	})
	When("specific supportGroupCcrns filter is applied", func() {
		BeforeEach(func() {
			filter = &entity.SupportGroupFilter{
				CCRN: []*string{&ccrn},
			}

			db.On("GetSupportGroupCcrns", mock.Anything, filter).Return([]string{ccrn}, nil)
		})
		It("returns filtered userGroups according to the service type", func() {
			supportGroupHandler = sg.NewSupportGroupHandler(handlerContext)
			res, err := supportGroupHandler.ListSupportGroupCcrns(context.Background(), filter, options)
			Expect(err).To(BeNil(), "no error should be thrown")
			Expect(res).Should(ConsistOf(ccrn), "should only consist of supportGroup")
		})
	})
})
