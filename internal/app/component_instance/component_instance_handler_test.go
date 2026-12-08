// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package component_instance_test

import (
	"context"
	"errors"
	"math"
	"strconv"
	"testing"

	"github.com/cloudoperators/heureka/internal/app/common"
	ci "github.com/cloudoperators/heureka/internal/app/component_instance"
	"github.com/cloudoperators/heureka/internal/app/event"
	"github.com/cloudoperators/heureka/internal/database/mariadb"
	dbtest "github.com/cloudoperators/heureka/internal/database/mariadb/test"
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

func TestComponentInstanceHandler(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Component Instance Service Test Suite")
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

func componentInstanceFilter() *entity.ComponentInstanceFilter {
	return &entity.ComponentInstanceFilter{
		Paginated: entity.Paginated{
			First: nil,
			After: nil,
		},
		IssueMatchId: nil,
		CCRN:         nil,
	}
}

var _ = Describe(
	"When listing Component Instances",
	Label("app", "ListComponentInstances"),
	func() {
		var (
			er                       event.EventRegistry
			db                       *mocks.MockDatabase
			componentInstanceHandler ci.ComponentInstanceHandler
			ctx                      context.Context
			filter                   *entity.ComponentInstanceFilter
			options                  *entity.ListOptions
		)

		BeforeEach(func() {
			db = mocks.NewMockDatabase(GinkgoT())
			er = event.NewEventRegistry(db, handlerContext.Authz)

			ctx = common.NewAdminContext() // Use admin context for testing
			options = entity.NewListOptions()
			filter = componentInstanceFilter()
			handlerContext.DB = db
			handlerContext.EventReg = er
		})

		When("the list option does include the totalCount", func() {
			BeforeEach(func() {
				options.ShowTotalCount = true

				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
				db.On("GetComponentInstances", mock.Anything, filter, []entity.Order{}).
					Return([]entity.ComponentInstanceResult{}, nil)
				db.On("CountComponentInstances", mock.Anything, filter).Return(int64(1337), nil)
			})

			It("shows the total count in the results", func() {
				componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
				componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
				res, err := componentInstanceHandler.ListComponentInstances(ctx, filter, options)
				Expect(err).To(BeNil(), "no error should be thrown")
				Expect(
					*res.TotalCount,
				).Should(BeEquivalentTo(int64(1337)), "return correct Totalcount")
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
					componentInstances := []entity.ComponentInstanceResult{}

					for _, ci := range test.NNewFakeComponentInstances(resElements) {
						cursor, _ := mariadb.EncodeCursor(
							mariadb.WithComponentInstance([]entity.Order{}, ci),
						)
						componentInstances = append(
							componentInstances,
							entity.ComponentInstanceResult{
								WithCursor:        entity.WithCursor{Value: cursor},
								ComponentInstance: new(ci),
							},
						)
					}

					cursors := lo.Map(
						componentInstances,
						func(m entity.ComponentInstanceResult, _ int) string {
							cursor, _ := mariadb.EncodeCursor(
								mariadb.WithComponentInstance(
									[]entity.Order{},
									*m.ComponentInstance,
								),
							)

							return cursor
						},
					)

					var i int64 = 0
					for len(cursors) < dbElements {
						i++
						componentInstance := test.NewFakeComponentInstanceEntity()
						c, _ := mariadb.EncodeCursor(
							mariadb.WithComponentInstance([]entity.Order{}, componentInstance),
						)
						cursors = append(cursors, c)
					}

					db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
					db.On("GetComponentInstances", mock.Anything, filter, []entity.Order{}).
						Return(componentInstances, nil)
					db.On("GetAllComponentInstanceCursors", mock.Anything, filter, []entity.Order{}).
						Return(cursors, nil)

					componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
					componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
					res, err := componentInstanceHandler.ListComponentInstances(
						ctx,
						filter,
						options,
					)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(
						*res.PageInfo.HasNextPage,
					).To(BeEquivalentTo(hasNextPage), "correct hasNextPage indicator")
					Expect(len(res.Elements)).To(BeEquivalentTo(resElements))
					Expect(
						len(res.PageInfo.Pages),
					).To(BeEquivalentTo(int(math.Ceil(float64(dbElements)/float64(pageSize)))), "correct  number of pages")
				},
				Entry(
					"When  pageSize is 1 and the database was returning 2 elements",
					1,
					2,
					1,
					true,
				),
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

		Context("when GetComponentInstances fails", func() {
			It("should return Internal error", func() {
				// Mock database error
				dbError := errors.New("database connection failed")

				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
				db.On("GetComponentInstances", mock.Anything, filter, []entity.Order{}).
					Return([]entity.ComponentInstanceResult{}, dbError)

				componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
				componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
				result, err := componentInstanceHandler.ListComponentInstances(ctx, filter, options)

				Expect(result).To(BeNil(), "no result should be returned")
				Expect(err).ToNot(BeNil(), "error should be returned")

				// Verify it's our structured error with correct code
				var appErr *appErrors.Error
				Expect(errors.As(err, &appErr)).To(BeTrue(), "should be application error")
				Expect(appErr.Code).To(Equal(appErrors.Internal), "should be Internal error")
				Expect(
					appErr.Entity,
				).To(Equal("ComponentInstances"), "should reference ComponentInstances entity")
				Expect(appErr.ID).To(Equal(""), "should have empty ID for list operation")
				Expect(
					appErr.Op,
				).To(Equal("componentInstanceHandler.ListComponentInstances"), "should include operation")
				Expect(
					appErr.Err.Error(),
				).To(ContainSubstring("database connection failed"), "should contain original error message")
			})
		})

		Context("when GetAllComponentInstanceCursors fails", func() {
			BeforeEach(func() {
				options.ShowPageInfo = true
				filter.First = new(10)
			})

			It("should return Internal error", func() {
				componentInstances := []entity.ComponentInstanceResult{}

				for _, ci := range test.NNewFakeComponentInstances(5) {
					cursor, _ := mariadb.EncodeCursor(
						mariadb.WithComponentInstance([]entity.Order{}, ci),
					)
					componentInstances = append(componentInstances, entity.ComponentInstanceResult{
						WithCursor:        entity.WithCursor{Value: cursor},
						ComponentInstance: new(ci),
					})
				}

				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
				db.On("GetComponentInstances", mock.Anything, filter, []entity.Order{}).
					Return(componentInstances, nil)

				cursorsError := errors.New("cursor database error")
				db.On("GetAllComponentInstanceCursors", mock.Anything, filter, []entity.Order{}).
					Return([]string{}, cursorsError)

				componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
				componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
				result, err := componentInstanceHandler.ListComponentInstances(ctx, filter, options)

				Expect(result).To(BeNil(), "no result should be returned")
				Expect(err).ToNot(BeNil(), "error should be returned")

				var appErr *appErrors.Error
				Expect(errors.As(err, &appErr)).To(BeTrue(), "should be application error")
				Expect(appErr.Code).To(Equal(appErrors.Internal), "should be Internal error")
				Expect(
					appErr.Entity,
				).To(Equal("ComponentInstanceCursors"), "should reference ComponentInstanceCursors entity")
				Expect(appErr.ID).To(Equal(""), "should have empty ID for list operation")
				Expect(
					appErr.Op,
				).To(Equal("componentInstanceHandler.ListComponentInstances"), "should include operation")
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
				authEnabled := false
				cfg = common.GetTestConfig(authEnabled)
				enableLogs := false
				handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
			})

			Context("and the user has no access to any services", func() {
				BeforeEach(func() {
					serviceIds := int64(-1)
					filter.ServiceId = []*int64{&serviceIds}

					db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
					db.On("GetComponentInstances", mock.Anything, filter, []entity.Order{}).
						Return([]entity.ComponentInstanceResult{}, nil)
				})

				It("should return no component instances", func() {
					componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
					res, err := componentInstanceHandler.ListComponentInstances(
						ctx,
						filter,
						options,
					)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(len(res.Elements)).Should(BeEquivalentTo(0), "return 0 results")
				})
			})

			Context(
				"and the filter includes a service Id that has component instances related to it",
				func() {
					var componentInstance entity.ComponentInstance

					BeforeEach(func() {
						sgId := int64(111)
						serviceId := int64(123)
						userId := int64(234)
						systemUserId := int64(1)
						filter.ServiceId = []*int64{&serviceId}
						componentInstance = test.NewFakeComponentInstanceEntity()

						db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
						db.On("GetComponentInstances", mock.Anything, filter, []entity.Order{}).
							Return([]entity.ComponentInstanceResult{{ComponentInstance: &componentInstance}}, nil)

						relations := []openfga.RelationInput{
							{ // create support group
								UserType:   openfga.TypeRole,
								UserId:     openfga.UserIdFromInt(systemUserId),
								Relation:   openfga.RelRole,
								ObjectType: openfga.TypeSupportGroup,
								ObjectId:   openfga.ObjectIdFromInt(sgId),
							},
							{ // create service
								UserType:   openfga.TypeRole,
								UserId:     openfga.UserIdFromInt(systemUserId),
								Relation:   openfga.RelRole,
								ObjectType: openfga.TypeService,
								ObjectId:   openfga.ObjectIdFromInt(serviceId),
							},
							{ // create component instance
								UserType:   openfga.TypeRole,
								UserId:     openfga.UserIdFromInt(systemUserId),
								Relation:   openfga.RelRole,
								ObjectType: openfga.TypeComponentInstance,
								ObjectId:   openfga.ObjectIdFromInt(componentInstance.Id),
							},
							{ // link user to support group
								UserType:   openfga.TypeUser,
								UserId:     openfga.UserIdFromInt(userId),
								Relation:   openfga.RelMember,
								ObjectType: openfga.TypeSupportGroup,
								ObjectId:   openfga.ObjectIdFromInt(sgId),
							},
							{ // link service to support group
								UserType:   openfga.TypeSupportGroup,
								UserId:     openfga.UserIdFromInt(sgId),
								Relation:   openfga.RelSupportGroup,
								ObjectType: openfga.TypeService,
								ObjectId:   openfga.ObjectIdFromInt(serviceId),
							},
							{ // Link component instance to service
								UserType:   openfga.TypeService,
								UserId:     openfga.UserIdFromInt(serviceId),
								Relation:   openfga.RelRelatedService,
								ObjectType: openfga.TypeComponentInstance,
								ObjectId:   openfga.ObjectIdFromInt(componentInstance.Id),
							},
						}

						err := handlerContext.Authz.AddRelationBulk(relations)
						Expect(err).To(BeNil(), "no error should be thrown when adding relations")
					})

					It("should return the expected component instance in the result", func() {
						componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
						res, err := componentInstanceHandler.ListComponentInstances(
							ctx,
							filter,
							options,
						)
						Expect(err).To(BeNil(), "no error should be thrown")
						Expect(len(res.Elements)).Should(BeEquivalentTo(1), "return 1 result")
						Expect(
							res.Elements[0].CCRN,
						).To(BeEquivalentTo(componentInstance.CCRN))
						// check that the returned component instance is the expected one
					})
				},
			)
		})
	},
)

var _ = Describe(
	"When creating ComponentInstance",
	Label("app", "CreateComponentInstance"),
	func() {
		var (
			er                       event.EventRegistry
			db                       *mocks.MockDatabase
			componentInstanceHandler ci.ComponentInstanceHandler
			componentInstance        entity.ComponentInstance
			r                        openfga.RelationInput
		)

		BeforeEach(func() {
			db = mocks.NewMockDatabase(GinkgoT())
			er = event.NewEventRegistry(db, handlerContext.Authz)
			componentInstance = test.NewFakeComponentInstanceEntity()

			handlerContext.Authz.RemoveAllRelations()

			handlerContext.DB = db
			handlerContext.EventReg = er
		})

		Context("with valid input", func() {
			It("creates componentInstance", func() {
				db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{123}, nil)
				db.On("CreateComponentInstance", mock.AnythingOfType("*entity.ComponentInstance")).
					Return(&componentInstance, nil)

				componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
				componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
				// Ensure type is allowed if ParentId is set
				componentInstance.Type = "RecordSet"
				componentInstance.ParentId = 1234
				// Set ComponentVersionId to 0 to test creation without it
				componentInstance.ComponentVersionId = 0
				newComponentInstance, err := componentInstanceHandler.CreateComponentInstance(
					common.NewAdminContext(),
					&componentInstance,
					nil,
				)
				Expect(err).To(BeNil(), "no error should be thrown")
				Expect(newComponentInstance.Id).NotTo(BeEquivalentTo(0))
				By("setting fields", func() {
					Expect(newComponentInstance.CCRN).To(BeEquivalentTo(componentInstance.CCRN))
					Expect(newComponentInstance.Region).To(BeEquivalentTo(componentInstance.Region))
					Expect(
						newComponentInstance.Cluster,
					).To(BeEquivalentTo(componentInstance.Cluster))
					Expect(
						newComponentInstance.Namespace,
					).To(BeEquivalentTo(componentInstance.Namespace))
					Expect(newComponentInstance.Domain).To(BeEquivalentTo(componentInstance.Domain))
					Expect(
						newComponentInstance.Project,
					).To(BeEquivalentTo(componentInstance.Project))
					Expect(newComponentInstance.Pod).To(BeEquivalentTo(componentInstance.Pod))
					Expect(
						newComponentInstance.Container,
					).To(BeEquivalentTo(componentInstance.Container))
					Expect(newComponentInstance.Type).To(BeEquivalentTo(componentInstance.Type))
					Expect(
						newComponentInstance.Context,
					).To(BeEquivalentTo(componentInstance.Context))
					Expect(newComponentInstance.Count).To(BeEquivalentTo(componentInstance.Count))
					Expect(
						newComponentInstance.ComponentVersionId,
					).To(BeEquivalentTo(componentInstance.ComponentVersionId))
					Expect(
						newComponentInstance.ServiceId,
					).To(BeEquivalentTo(componentInstance.ServiceId))
					Expect(
						newComponentInstance.ParentId,
					).To(BeEquivalentTo(componentInstance.ParentId))
				})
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
						ciFake := test.NewFakeComponentInstanceEntity()
						createEvent := &ci.CreateComponentInstanceEvent{
							ComponentInstance: &ciFake,
						}

						r = openfga.RelationInput{
							UserType:   openfga.TypeRole,
							UserId:     openfga.UserId(openfga.SystemRoleId),
							ObjectType: openfga.TypeComponentInstance,
							Relation:   openfga.RelRole,
						}

						// Use type assertion to convert a CreateServiceEvent into an Event
						var event event.Event = createEvent

						resourceId := strconv.FormatInt(createEvent.ComponentInstance.Id, 10)
						r.ObjectId = openfga.ObjectId(resourceId)
						// Simulate event
						ci.OnComponentInstanceCreateAuthz(db, event, handlerContext.Authz)

						ok, err := handlerContext.Authz.CheckPermission(r)
						Expect(err).To(BeNil(), "no error should be thrown")
						Expect(ok).To(BeTrue(), "permission should be granted")
					})
				})
			})

			Context("and checking write permission for CreateComponentInstance", func() {
				It("denies creation when the user lacks can_write permission on the parent service", func() {
					userId := int64(9401)
					db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)

					newCi := test.NewFakeComponentInstanceEntity()
					newCi.Type = "RecordSet"
					componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
					_, err := componentInstanceHandler.CreateComponentInstance(common.NewAdminContext(), &newCi, nil)

					expectPermissionDenied(err)
				})

				It("allows creation when the user has can_write permission on the parent service", func() {
					userId := int64(9401)
					db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)

					newCi := test.NewFakeComponentInstanceEntity()
					newCi.Type = "RecordSet"
					db.On("CreateComponentInstance", mock.AnythingOfType("*entity.ComponentInstance")).Return(&newCi, nil)

					err := handlerContext.Authz.AddRelation(openfga.RelationInput{
						UserType:   openfga.TypeUser,
						UserId:     openfga.UserIdFromInt(userId),
						Relation:   openfga.RelCanWrite,
						ObjectType: openfga.TypeService,
						ObjectId:   openfga.ObjectIdFromInt(newCi.ServiceId),
					})
					Expect(err).To(BeNil(), "no error should be thrown when adding relation")

					componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
					newComponentInstance, err := componentInstanceHandler.CreateComponentInstance(common.NewAdminContext(), &newCi, nil)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(newComponentInstance).NotTo(BeNil(), "componentInstance should be returned")
				})
			})
		})
	},
)

var _ = Describe(
	"When updating ComponentInstance",
	Label("app", "UpdateComponentInstance"),
	func() {
		var (
			er                       event.EventRegistry
			db                       *mocks.MockDatabase
			componentInstanceHandler ci.ComponentInstanceHandler
			componentInstance        entity.ComponentInstanceResult
			filter                   *entity.ComponentInstanceFilter
		)

		BeforeEach(func() {
			db = mocks.NewMockDatabase(GinkgoT())
			er = event.NewEventRegistry(db, handlerContext.Authz)
			componentInstance = test.NewFakeComponentInstanceResult()

			handlerContext.Authz.RemoveAllRelations()

			first := 10
			after := ""
			filter = &entity.ComponentInstanceFilter{
				Paginated: entity.Paginated{
					First: &first,
					After: &after,
				},
			}
			handlerContext.DB = db
			handlerContext.EventReg = er
		})
		Context("with valid input", func() {
			It("updates componentInstance", func() {
				db.On("GetAllUserIds", mock.Anything, mock.Anything).
					Return([]int64{123}, nil)
					// Changed: return actual user ID
				db.On("UpdateComponentInstance", componentInstance.ComponentInstance).Return(nil)

				componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
				componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
				componentInstance.Region = "NewRegion"
				componentInstance.Cluster = "NewCluster"
				componentInstance.Namespace = "NewNamespace"
				componentInstance.Domain = "NewDomain"
				componentInstance.Project = "NewProject"
				componentInstance.Pod = "NewPod"
				componentInstance.Container = "NewContainer"
				componentInstance.Type = "RecordSet"
				componentInstance.Context = &entity.Json{"my_ip": "192.168.0.0"}
				componentInstance.ParentId = 1234
				componentInstance.CCRN = dbtest.GenerateFakeCcrn(
					componentInstance.Cluster,
					componentInstance.Namespace,
				)
				filter.Id = []*int64{&componentInstance.Id}
				db.On("GetComponentInstances", mock.Anything, filter, []entity.Order{}).
					Return([]entity.ComponentInstanceResult{componentInstance}, nil)
				updatedComponentInstance, err := componentInstanceHandler.UpdateComponentInstance(
					common.NewAdminContext(),
					componentInstance.ComponentInstance,
					nil,
				)
				Expect(err).To(BeNil(), "no error should be thrown")
				By("setting fields", func() {
					Expect(updatedComponentInstance.CCRN).To(BeEquivalentTo(componentInstance.CCRN))
					Expect(
						updatedComponentInstance.Region,
					).To(BeEquivalentTo(componentInstance.Region))
					Expect(
						updatedComponentInstance.Cluster,
					).To(BeEquivalentTo(componentInstance.Cluster))
					Expect(
						updatedComponentInstance.Namespace,
					).To(BeEquivalentTo(componentInstance.Namespace))
					Expect(
						updatedComponentInstance.Domain,
					).To(BeEquivalentTo(componentInstance.Domain))
					Expect(
						updatedComponentInstance.Project,
					).To(BeEquivalentTo(componentInstance.Project))
					Expect(updatedComponentInstance.Pod).To(BeEquivalentTo(componentInstance.Pod))
					Expect(
						updatedComponentInstance.Container,
					).To(BeEquivalentTo(componentInstance.Container))
					Expect(updatedComponentInstance.Type).To(BeEquivalentTo(componentInstance.Type))
					Expect(
						updatedComponentInstance.Context,
					).To(BeEquivalentTo(componentInstance.Context))
					Expect(
						updatedComponentInstance.Count,
					).To(BeEquivalentTo(componentInstance.Count))
					Expect(
						updatedComponentInstance.ComponentVersionId,
					).To(BeEquivalentTo(componentInstance.ComponentVersionId))
					Expect(
						updatedComponentInstance.ServiceId,
					).To(BeEquivalentTo(componentInstance.ServiceId))
					Expect(
						updatedComponentInstance.ParentId,
					).To(BeEquivalentTo(componentInstance.ParentId))
				})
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

			Context("when handling an UpdateComponentInstanceEvent", func() {
				It("should update service and component_version relations in openfga", func() {
					ciFake := test.NewFakeComponentInstanceEntity()
					oldServiceId := int64(111)
					newServiceId := int64(222)
					oldComponentVersionId := int64(333)
					newComponentVersionId := int64(444)

					// Add initial relations
					initialServiceRelation := openfga.RelationInput{
						UserType:   openfga.TypeService,
						UserId:     openfga.UserIdFromInt(oldServiceId),
						Relation:   openfga.RelRelatedService,
						ObjectType: openfga.TypeComponentInstance,
						ObjectId:   openfga.ObjectIdFromInt(ciFake.Id),
					}
					initialComponentVersionRelation := openfga.RelationInput{
						UserType:   openfga.TypeComponentInstance,
						UserId:     openfga.UserIdFromInt(ciFake.Id),
						Relation:   openfga.RelComponentInstance,
						ObjectType: openfga.TypeComponentVersion,
						ObjectId:   openfga.ObjectIdFromInt(oldComponentVersionId),
					}

					handlerContext.Authz.AddRelationBulk([]openfga.RelationInput{
						initialServiceRelation,
						initialComponentVersionRelation,
					})

					// Fake update event with new service and component_version ids
					ciFake.ServiceId = newServiceId
					ciFake.ComponentVersionId = newComponentVersionId
					updateEvent := &ci.UpdateComponentInstanceEvent{
						ComponentInstance: &ciFake,
					}

					var event event.Event = updateEvent

					// Simulate event
					ci.OnComponentInstanceUpdateAuthz(db, event, handlerContext.Authz)

					// Check that the old relations are gone
					remainingOldService, err := handlerContext.Authz.ListRelations(
						initialServiceRelation,
					)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(
						remainingOldService,
					).To(BeEmpty(), "old service relation should be removed")

					remainingOldComponentVersion, err := handlerContext.Authz.ListRelations(
						initialComponentVersionRelation,
					)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(
						remainingOldComponentVersion,
					).To(BeEmpty(), "old component_version relation should be removed")

					// Check that the new relations exist
					newServiceRelation := openfga.RelationInput{
						UserType:   openfga.TypeService,
						UserId:     openfga.UserIdFromInt(newServiceId),
						Relation:   openfga.RelRelatedService,
						ObjectType: openfga.TypeComponentInstance,
						ObjectId:   openfga.ObjectIdFromInt(ciFake.Id),
					}
					newComponentVersionRelation := openfga.RelationInput{
						UserType:   openfga.TypeComponentInstance,
						UserId:     openfga.UserIdFromInt(ciFake.Id),
						Relation:   openfga.RelComponentInstance,
						ObjectType: openfga.TypeComponentVersion,
						ObjectId:   openfga.ObjectIdFromInt(newComponentVersionId),
					}
					remainingNewService, err := handlerContext.Authz.ListRelations(
						newServiceRelation,
					)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(
						remainingNewService,
					).NotTo(BeEmpty(), "new service relation should exist")

					remainingNewComponentVersion, err := handlerContext.Authz.ListRelations(
						newComponentVersionRelation,
					)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(
						remainingNewComponentVersion,
					).NotTo(BeEmpty(), "new component_version relation should exist")
				})

				It("should update only the service relation in openfga", func() {
					ciFake := test.NewFakeComponentInstanceEntity()
					oldServiceId := int64(111)
					newServiceId := int64(222)
					oldComponentVersionId := int64(333)

					// Add initial relations
					initialServiceRelation := openfga.RelationInput{
						UserType:   openfga.TypeService,
						UserId:     openfga.UserIdFromInt(oldServiceId),
						Relation:   openfga.RelRelatedService,
						ObjectType: openfga.TypeComponentInstance,
						ObjectId:   openfga.ObjectIdFromInt(ciFake.Id),
					}
					initialComponentVersionRelation := openfga.RelationInput{
						UserType:   openfga.TypeComponentInstance,
						UserId:     openfga.UserIdFromInt(ciFake.Id),
						Relation:   openfga.RelComponentInstance,
						ObjectType: openfga.TypeComponentVersion,
						ObjectId:   openfga.ObjectIdFromInt(oldComponentVersionId),
					}

					handlerContext.Authz.AddRelationBulk([]openfga.RelationInput{
						initialServiceRelation,
						initialComponentVersionRelation,
					})

					// Fake update event with new service and component_version ids
					ciFake.ServiceId = newServiceId
					ciFake.ComponentVersionId = oldComponentVersionId // need to pass old id otherwise fake ci will use a new random id
					updateEvent := &ci.UpdateComponentInstanceEvent{
						ComponentInstance: &ciFake,
					}

					var event event.Event = updateEvent

					// Simulate event
					ci.OnComponentInstanceUpdateAuthz(db, event, handlerContext.Authz)

					// Check that the old relations are gone
					remainingOldService, err := handlerContext.Authz.ListRelations(
						initialServiceRelation,
					)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(
						remainingOldService,
					).To(BeEmpty(), "old service relation should be removed")

					// Check that the new relation exists
					newServiceRelation := openfga.RelationInput{
						UserType:   openfga.TypeService,
						UserId:     openfga.UserIdFromInt(newServiceId),
						Relation:   openfga.RelRelatedService,
						ObjectType: openfga.TypeComponentInstance,
						ObjectId:   openfga.ObjectIdFromInt(ciFake.Id),
					}
					remainingNewService, err := handlerContext.Authz.ListRelations(
						newServiceRelation,
					)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(
						remainingNewService,
					).NotTo(BeEmpty(), "new service relation should exist")

					// Check that the old component_version relation still exists
					remainingOldComponentVersion, err := handlerContext.Authz.ListRelations(
						initialComponentVersionRelation,
					)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(
						remainingOldComponentVersion,
					).ToNot(BeEmpty(), "old component_version relation should remain")
				})
			})

			Context("and checking write permission for UpdateComponentInstance", func() {
				It("denies the update when the user lacks can_write permission on the component instance", func() {
					userId := int64(9402)
					db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)

					componentInstance.ComponentInstance.ParentId = 0
					componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
					_, err := componentInstanceHandler.UpdateComponentInstance(common.NewAdminContext(), componentInstance.ComponentInstance, nil)

					expectPermissionDenied(err)
				})

				It("allows the update when the user has can_write permission on the component instance", func() {
					userId := int64(9402)
					db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)
					componentInstance.ComponentInstance.ParentId = 0
					db.On("UpdateComponentInstance", componentInstance.ComponentInstance).Return(nil)

					err := handlerContext.Authz.AddRelation(openfga.RelationInput{
						UserType:   openfga.TypeUser,
						UserId:     openfga.UserIdFromInt(userId),
						Relation:   openfga.RelCanWrite,
						ObjectType: openfga.TypeComponentInstance,
						ObjectId:   openfga.ObjectIdFromInt(componentInstance.Id),
					})
					Expect(err).To(BeNil(), "no error should be thrown when adding relation")

					filter.Id = []*int64{&componentInstance.Id}
					db.On("GetComponentInstances", mock.Anything, mock.MatchedBy(func(f *entity.ComponentInstanceFilter) bool {
						return len(f.Id) == 1 && *f.Id[0] == componentInstance.Id
					}), []entity.Order{}).Return([]entity.ComponentInstanceResult{componentInstance}, nil)

					componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
					updatedComponentInstance, err := componentInstanceHandler.UpdateComponentInstance(common.NewAdminContext(), componentInstance.ComponentInstance, nil)
					Expect(err).To(BeNil(), "no error should be thrown")
					Expect(updatedComponentInstance).NotTo(BeNil(), "componentInstance should be returned")
				})
			})
		})
	},
)

var _ = Describe(
	"When deleting ComponentInstance",
	Label("app", "DeleteComponentInstance"),
	func() {
		var (
			er                       event.EventRegistry
			db                       *mocks.MockDatabase
			componentInstanceHandler ci.ComponentInstanceHandler
			id                       int64
			filter                   *entity.ComponentInstanceFilter
			ctx                      context.Context
		)

		BeforeEach(func() {
			db = mocks.NewMockDatabase(GinkgoT())
			er = event.NewEventRegistry(db, handlerContext.Authz)
			handlerContext.Authz.RemoveAllRelations()

			id = 1
			first := 10
			after := ""
			filter = &entity.ComponentInstanceFilter{
				Paginated: entity.Paginated{
					First: &first,
					After: &after,
				},
			}
			handlerContext.DB = db
			handlerContext.EventReg = er
			ctx = common.NewAdminContext() // Use admin context for testing
		})

		Context("with valid input", func() {
			It("deletes componentInstance", func() {
				db.On("GetAllUserIds", mock.Anything, mock.Anything).
					Return([]int64{123}, nil)
					// Changed: return actual user ID
				db.On("DeleteComponentInstance", id, int64(123)).
					Return(nil)
					// Changed: specify exact user ID
				componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
				componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)

				db.On("GetComponentInstances", mock.Anything, filter, []entity.Order{}).
					Return([]entity.ComponentInstanceResult{}, nil)

				err := componentInstanceHandler.DeleteComponentInstance(
					common.NewAdminContext(),
					id,
				)
				Expect(err).To(BeNil(), "no error should be thrown")

				filter.Id = []*int64{&id}
				lo := entity.NewListOptions()
				componentInstances, err := componentInstanceHandler.ListComponentInstances(
					ctx,
					filter,
					lo,
				)
				Expect(err).To(BeNil(), "no error should be thrown")
				Expect(
					componentInstances.Elements,
				).To(BeEmpty(), "component instance should be deleted")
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

				Context("when handling a DeleteComponentInstanceEvent", func() {
					Context("when new component instance is deleted", func() {
						It(
							"should delete tuples related to that component instance in openfga",
							func() {
								// Test OnComponentInstanceDeleteAuthz against all possible
								// relations
								ciFake := test.NewFakeComponentInstanceEntity()
								deleteEvent := &ci.DeleteComponentInstanceEvent{
									ComponentInstanceID: ciFake.Id,
								}
								objectId := openfga.ObjectIdFromInt(deleteEvent.ComponentInstanceID)
								userId := openfga.UserIdFromInt(deleteEvent.ComponentInstanceID)
								relations := []openfga.RelationInput{
									{ // role - component_instance: a role is assigned to the component instance
										UserType:   openfga.TypeRole,
										UserId:     openfga.IDRole,
										ObjectId:   objectId,
										ObjectType: openfga.TypeComponentInstance,
										Relation:   openfga.RelRole,
									},
									{ // service - component_instance: a service is related to the component instance
										UserType:   openfga.TypeService,
										UserId:     openfga.IDService,
										ObjectId:   objectId,
										ObjectType: openfga.TypeComponentInstance,
										Relation:   openfga.RelRelatedService,
									},
									{ // user - component_instance: a user can view the component instance
										UserType:   openfga.TypeUser,
										UserId:     openfga.IDUser,
										ObjectId:   objectId,
										ObjectType: openfga.TypeComponentInstance,
										Relation:   openfga.RelCanView,
									},
									{ // component_instance - component_version: a component instance is related to a component version
										UserType:   openfga.TypeComponentInstance,
										UserId:     userId,
										ObjectId:   openfga.IDComponentVersion,
										ObjectType: openfga.TypeComponentVersion,
										Relation:   openfga.RelComponentInstance,
									},
									{ // component_instance - issue_match: a component instance is related to an issue match
										UserType:   openfga.TypeComponentInstance,
										UserId:     userId,
										ObjectId:   openfga.IDIssueMatch,
										ObjectType: openfga.TypeIssueMatch,
										Relation:   openfga.RelComponentInstance,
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
								ci.OnComponentInstanceDeleteAuthz(db, event, handlerContext.Authz)

								// get the number of relations after deletion
								relCountAfter := 0

								for _, r := range relations {
									relations, err := handlerContext.Authz.ListRelations(r)
									Expect(err).To(BeNil(), "no error should be thrown")

									relCountAfter += len(relations)
								}
								// Expect(relCountAfter < relCountBefore).To(BeTrue(), "less
								// relations after deletion")
								Expect(
									relCountAfter,
								).To(BeEquivalentTo(0), "no relations should exist after deletion")

								// verify that relations were deleted
								for _, r := range relations {
									ok, err := handlerContext.Authz.CheckPermission(r)
									Expect(err).To(BeNil(), "no error should be thrown")
									Expect(ok).To(BeFalse(), "permission should NOT be granted")
								}
							},
						)
					})
				})

				Context("and checking write permission for DeleteComponentInstance", func() {
					It("denies deletion when the user lacks can_write permission on the component instance", func() {
						userId := int64(9403)
						db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)

						componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
						err := componentInstanceHandler.DeleteComponentInstance(common.NewAdminContext(), id)

						expectPermissionDenied(err)
					})

					It("allows deletion when the user has can_write permission on the component instance", func() {
						userId := int64(9403)
						db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)
						db.On("DeleteComponentInstance", id, mock.Anything).Return(nil)

						err := handlerContext.Authz.AddRelation(openfga.RelationInput{
							UserType:   openfga.TypeUser,
							UserId:     openfga.UserIdFromInt(userId),
							Relation:   openfga.RelCanWrite,
							ObjectType: openfga.TypeComponentInstance,
							ObjectId:   openfga.ObjectIdFromInt(id),
						})
						Expect(err).To(BeNil(), "no error should be thrown when adding relation")

						componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
						err = componentInstanceHandler.DeleteComponentInstance(common.NewAdminContext(), id)
						Expect(err).To(BeNil(), "no error should be thrown")
					})
				})
			})
		})
	},
)

var _ = Describe("When listing CCRN", Label("app", "ListCcrn"), func() {
	var (
		er                       event.EventRegistry
		db                       *mocks.MockDatabase
		componentInstanceHandler ci.ComponentInstanceHandler
		filter                   *entity.ComponentInstanceFilter
		options                  *entity.ListOptions
		CCRN                     string
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		er = event.NewEventRegistry(db, handlerContext.Authz)
		options = entity.NewListOptions()
		filter = componentInstanceFilter()
		CCRN = "ca9d963d-b441-4167-b08d-086e76186653"
		handlerContext.DB = db
		handlerContext.EventReg = er
	})

	When("no filters are used", func() {
		BeforeEach(func() {
			db.On("GetCcrn", mock.Anything, filter).Return([]string{}, nil)
		})

		It("it return the results", func() {
			componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
			componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
			res, err := componentInstanceHandler.ListCcrns(context.Background(), filter, options)
			Expect(err).To(BeNil(), "no error should be thrown")
			Expect(res).Should(BeEmpty(), "return correct result")
		})
	})

	When("specific CCRN filter is applied", func() {
		BeforeEach(func() {
			filter = &entity.ComponentInstanceFilter{
				CCRN: []*string{&CCRN},
			}

			db.On("GetCcrn", mock.Anything, filter).Return([]string{CCRN}, nil)
		})
		It("returns filtered CCRN according to the CCRN type", func() {
			componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
			componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
			res, err := componentInstanceHandler.ListCcrns(context.Background(), filter, options)
			Expect(err).To(BeNil(), "no error should be thrown")
			Expect(res).Should(ConsistOf(CCRN), "should only consist of CCRN")
		})
	})

	// NEW: Add error handling test case
	Context("when database operation fails", func() {
		It("should return Internal error", func() {
			// Mock database error
			dbError := errors.New("database connection failed")
			db.On("GetCcrn", mock.Anything, filter).Return([]string{}, dbError)

			componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
			componentInstanceHandler = ci.NewComponentInstanceHandler(handlerContext)
			result, err := componentInstanceHandler.ListCcrns(context.Background(), filter, options)

			Expect(result).To(BeNil(), "no result should be returned")
			Expect(err).ToNot(BeNil(), "error should be returned")

			// Verify it's our structured error with correct code
			var appErr *appErrors.Error
			Expect(errors.As(err, &appErr)).To(BeTrue(), "should be application error")
			Expect(appErr.Code).To(Equal(appErrors.Internal), "should be Internal error")
			Expect(
				appErr.Entity,
			).To(Equal("ComponentInstanceCcrns"), "should reference ComponentInstanceCcrns entity")
			Expect(appErr.ID).To(Equal(""), "should have empty ID for list operation")
			Expect(
				appErr.Op,
			).To(Equal("componentInstanceHandler.ListCcrns"), "should include operation")
			Expect(
				appErr.Err.Error(),
			).To(ContainSubstring("database connection failed"), "should contain original error message")
		})
	})
})
