//// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
//// SPDX-License-Identifier: Apache-2.0

package issue_variant_test

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/event"
	"github.com/cloudoperators/heureka/internal/app/issue_repository"
	iv "github.com/cloudoperators/heureka/internal/app/issue_variant"
	"github.com/cloudoperators/heureka/internal/database/mariadb"
	"github.com/cloudoperators/heureka/internal/entity"
	"github.com/cloudoperators/heureka/internal/entity/test"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/cloudoperators/heureka/internal/mocks"
	"github.com/cloudoperators/heureka/internal/openfga"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	mock "github.com/stretchr/testify/mock"
)

func expectPermissionDenied(err error) {
	Expect(err).ToNot(BeNil(), "an error should be thrown")

	var appErr *appErrors.Error
	Expect(errors.As(err, &appErr)).To(BeTrue(), "should be application error")
	Expect(appErr.Code).To(Equal(appErrors.PermissionDenied), "should be PermissionDenied error")
}

func TestIssueVariantHandler(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "IssueVariant Service Test Suite")
}

var (
	er    event.EventRegistry
	authz openfga.Authorization
)

var _ = BeforeSuite(func() {
	authEnabled := false
	cfg := common.GetTestConfig(authEnabled)
	enableLogs := false
	db := mocks.NewMockDatabase(GinkgoT())
	authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
	er = event.NewEventRegistry(db, authz)
})

func issueVariantFilter() *entity.IssueVariantFilter {
	return &entity.IssueVariantFilter{
		Paginated: entity.Paginated{
			First: nil,
			After: nil,
		},
		IssueId:           nil,
		IssueRepositoryId: nil,
		ServiceId:         nil,
		IssueMatchId:      nil,
	}
}

func issueRepositoryFilter() *entity.IssueRepositoryFilter {
	return &entity.IssueRepositoryFilter{
		Paginated: entity.Paginated{
			First: nil,
			After: nil,
		},
		Id:          nil,
		ServiceId:   nil,
		Name:        nil,
		ServiceCCRN: nil,
	}
}

func issueVariantListOptions() *entity.ListOptions {
	return &entity.ListOptions{
		ShowTotalCount:      false,
		ShowPageInfo:        false,
		IncludeAggregations: false,
	}
}

var _ = Describe("When listing IssueVariants", Label("app", "ListIssueVariants"), func() {
	var (
		db                  *mocks.MockDatabase
		issueVariantHandler iv.IssueVariantHandler
		rs                  issue_repository.IssueRepositoryHandler
		filter              *entity.IssueVariantFilter
		options             *entity.ListOptions
		handlerContext      common.HandlerContext
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		options = issueVariantListOptions()
		filter = issueVariantFilter()
		handlerContext = common.HandlerContext{
			DB:       db,
			EventReg: er,
			Authz:    authz,
		}
		rs = issue_repository.NewIssueRepositoryHandler(handlerContext)
		db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil).Maybe()
	})

	When("the list option does include the totalCount", func() {
		BeforeEach(func() {
			options.ShowTotalCount = true

			db.On("GetIssueVariants", mock.Anything, filter, mock.Anything).
				Return([]entity.IssueVariantResult{}, nil)
			db.On("CountIssueVariants", mock.Anything, filter).Return(int64(1337), nil)
		})

		It("shows the total count in the results", func() {
			issueVariantHandler = iv.NewIssueVariantHandler(handlerContext, rs)
			res, err := issueVariantHandler.ListIssueVariants(context.Background(), filter, options)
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
				ivResults := []entity.IssueVariantResult{}

				for _, iv := range test.NNewFakeIssueVariants(resElements) {
					cursor, _ := mariadb.EncodeCursor(
						mariadb.WithIssueVariant([]entity.Order{}, iv),
					)
					ivResults = append(
						ivResults,
						entity.IssueVariantResult{
							WithCursor:   entity.WithCursor{Value: cursor},
							IssueVariant: new(iv),
						},
					)
				}

				cursors := lo.Map(ivResults, func(m entity.IssueVariantResult, _ int) string {
					cursor, _ := mariadb.EncodeCursor(
						mariadb.WithIssueVariant([]entity.Order{}, *m.IssueVariant),
					)

					return cursor
				})

				for i := 0; len(cursors) < dbElements; i++ {
					iv := test.NewFakeIssueVariantEntity(nil)
					c, _ := mariadb.EncodeCursor(mariadb.WithIssueVariant([]entity.Order{}, iv))
					cursors = append(cursors, c)
				}

				db.On("GetIssueVariants", mock.Anything, filter, mock.Anything).Return(ivResults, nil)
				db.On("GetAllIssueVariantCursors", mock.Anything, filter, mock.Anything).Return(cursors, nil)

				issueVariantHandler = iv.NewIssueVariantHandler(handlerContext, rs)
				res, err := issueVariantHandler.ListIssueVariants(context.Background(), filter, options)
				Expect(err).To(BeNil(), "no error should be thrown")
				Expect(
					*res.PageInfo.HasNextPage,
				).To(BeEquivalentTo(hasNextPage), "correct hasNextPage indicator")
				Expect(len(res.Elements)).To(BeEquivalentTo(resElements))
				Expect(
					len(res.PageInfo.Pages),
				).To(BeEquivalentTo(int(math.Ceil(float64(dbElements)/float64(pageSize)))), "correct  number of pages")
			},
			Entry("When pageSize is 1 and the database was returning 2 elements", 1, 2, 1, true),
			Entry("When pageSize is 10 and the database was returning 9 elements", 10, 9, 9, false),
			Entry(
				"When pageSize is 10 and the database was returning 11 elements",
				10,
				11,
				10,
				true,
			),
		)
	})
})

var _ = Describe(
	"When listing EffectiveIssueVariants",
	Label("app", "ListEffectiveIssueVariants"),
	func() {
		var (
			db                  *mocks.MockDatabase
			issueVariantHandler iv.IssueVariantHandler
			ivFilter            *entity.IssueVariantFilter
			irFilter            *entity.IssueRepositoryFilter
			options             *entity.ListOptions
			issueVariants       []entity.IssueVariant
			repositories        []entity.IssueRepository
			irResults           []entity.IssueRepositoryResult
			rs                  issue_repository.IssueRepositoryHandler
			handlerContext      common.HandlerContext
		)

		BeforeEach(func() {
			db = mocks.NewMockDatabase(GinkgoT())
			options = issueVariantListOptions()
			ivFilter = issueVariantFilter()
			irFilter = issueRepositoryFilter()
			first := 10
			ivFilter.First = &first

			var after string

			irFilter.First = &first
			irFilter.After = &after
			handlerContext = common.HandlerContext{
				DB:       db,
				EventReg: er,
				Authz:    authz,
			}
			rs = issue_repository.NewIssueRepositoryHandler(handlerContext)
			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil).Maybe()
		})

		When("having different priority", func() {
			BeforeEach(func() {
				issueVariants = test.NNewFakeIssueVariants(25)
				repositories = test.NNewFakeIssueRepositories(2)
				repositories[0].Priority = 1

				repositories[1].Priority = 2
				for i := range issueVariants {
					issueVariants[i].IssueRepositoryId = repositories[i%2].Id
				}

				irFilter.Id = lo.Map(issueVariants, func(item entity.IssueVariant, _ int) *int64 {
					return &item.IssueRepositoryId
				})

				ivResults := make([]entity.IssueVariantResult, 0, len(issueVariants))

				for _, iv := range issueVariants {
					ivResults = append(ivResults, entity.IssueVariantResult{
						IssueVariant: &iv,
					})
				}

				irResults = make([]entity.IssueRepositoryResult, 0, len(repositories))

				for _, ir := range repositories {
					irResults = append(irResults, entity.IssueRepositoryResult{
						IssueRepository: &ir,
					})
				}

				db.On("GetIssueVariants", mock.Anything, ivFilter, mock.Anything).Return(ivResults, nil)
				db.On("GetIssueRepositories", mock.Anything, irFilter, mock.Anything).Return(irResults, nil)
			})
			It("can list advisories", func() {
				issueVariantHandler = iv.NewIssueVariantHandler(handlerContext, rs)
				res, err := issueVariantHandler.ListEffectiveIssueVariants(context.Background(), ivFilter, options)
				Expect(err).To(BeNil(), "no error should be thrown")

				for _, item := range res.Elements {
					Expect(item.IssueRepositoryId).To(BeEquivalentTo(repositories[1].Id))
				}
			})
		})
		When("having same priority", func() {
			BeforeEach(func() {
				issueVariants = test.NNewFakeIssueVariants(25)
				repositories = test.NNewFakeIssueRepositories(2)
				repositories[0].Priority = 1

				repositories[1].Priority = 1
				for i := range issueVariants {
					issueVariants[i].IssueRepositoryId = repositories[i%2].Id
				}

				irFilter.Id = lo.Map(issueVariants, func(item entity.IssueVariant, _ int) *int64 {
					return &item.IssueRepositoryId
				})

				ivResults := make([]entity.IssueVariantResult, 0, len(issueVariants))

				for _, iv := range issueVariants {
					ivResults = append(ivResults, entity.IssueVariantResult{
						IssueVariant: &iv,
					})
				}

				irResults = make([]entity.IssueRepositoryResult, 0, len(repositories))

				for _, ir := range repositories {
					irResults = append(irResults, entity.IssueRepositoryResult{
						IssueRepository: &ir,
					})
				}

				db.On("GetIssueVariants", mock.Anything, ivFilter, mock.Anything).Return(ivResults, nil)
				db.On("GetIssueRepositories", mock.Anything, irFilter, mock.Anything).Return(irResults, nil)
			})
			It("can list issueVariants", func() {
				issueVariantHandler = iv.NewIssueVariantHandler(handlerContext, rs)
				res, err := issueVariantHandler.ListEffectiveIssueVariants(context.Background(), ivFilter, options)
				Expect(err).To(BeNil(), "no error should be thrown")

				ir_ids := lo.Map(res.Elements, func(item entity.IssueVariantResult, _ int) int64 {
					return item.IssueRepositoryId
				})
				Expect(lo.Contains(ir_ids, irResults[0].Id)).To(BeTrue())
				Expect(lo.Contains(ir_ids, irResults[1].Id)).To(BeTrue())
			})
		})
	},
)

var _ = Describe("When creating IssueVariant", Label("app", "CreateIssueVariant"), func() {
	var (
		db                  *mocks.MockDatabase
		issueVariantHandler iv.IssueVariantHandler
		issueVariant        entity.IssueVariant
		filter              *entity.IssueVariantFilter
		rs                  issue_repository.IssueRepositoryHandler
		handlerContext      common.HandlerContext
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		issueVariant = test.NewFakeIssueVariantEntity(nil)
		first := 10

		var after string

		filter = &entity.IssueVariantFilter{
			Paginated: entity.Paginated{
				First: &first,
				After: &after,
			},
		}
		handlerContext = common.HandlerContext{
			DB:       db,
			EventReg: er,
			Authz:    authz,
		}
		rs = issue_repository.NewIssueRepositoryHandler(handlerContext)
	})

	It("creates issueVariant", func() {
		filter.SecondaryName = []*string{&issueVariant.SecondaryName}

		db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
		db.On("CreateIssueVariant", &issueVariant).Return(&issueVariant, nil)

		issueVariantHandler = iv.NewIssueVariantHandler(handlerContext, rs)
		newIssueVariant, err := issueVariantHandler.CreateIssueVariant(
			common.NewAdminContext(),
			&issueVariant,
		)
		Expect(err).To(BeNil(), "no error should be thrown")
		Expect(newIssueVariant.Id).NotTo(BeEquivalentTo(0))
		By("setting fields", func() {
			Expect(newIssueVariant.SecondaryName).To(BeEquivalentTo(issueVariant.SecondaryName))
			Expect(newIssueVariant.Description).To(BeEquivalentTo(issueVariant.Description))
			Expect(
				newIssueVariant.IssueRepositoryId,
			).To(BeEquivalentTo(issueVariant.IssueRepositoryId))
			Expect(newIssueVariant.IssueId).To(BeEquivalentTo(issueVariant.IssueId))
			Expect(
				newIssueVariant.Severity.Cvss.Vector,
			).To(BeEquivalentTo(issueVariant.Severity.Cvss.Vector))
			Expect(newIssueVariant.Severity.Score).To(BeEquivalentTo(issueVariant.Severity.Score))
			Expect(newIssueVariant.Severity.Value).To(BeEquivalentTo(issueVariant.Severity.Value))
		})
	})

	Context("when authz is enabled", func() {
		BeforeEach(func() {
			authEnabled := true
			cfg := common.GetTestConfig(authEnabled)
			enableLogs := false
			handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
			handlerContext.Authz.RemoveAllRelations()
		})

		AfterEach(func() {
			authEnabled := false
			cfg := common.GetTestConfig(authEnabled)
			enableLogs := false
			handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
		})

		It("denies creation when the user lacks can_write permission on the parent issue repository", func() {
			userId := int64(9901)
			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)

			issueVariantHandler = iv.NewIssueVariantHandler(handlerContext, rs)
			_, err := issueVariantHandler.CreateIssueVariant(common.NewAdminContext(), &issueVariant)

			expectPermissionDenied(err)
		})

		It("allows creation when the user has can_write permission on the parent issue repository", func() {
			userId := int64(9901)
			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)
			db.On("CreateIssueVariant", &issueVariant).Return(&issueVariant, nil)

			err := handlerContext.Authz.AddRelation(openfga.RelationInput{
				UserType:   openfga.TypeUser,
				UserId:     openfga.UserIdFromInt(userId),
				Relation:   openfga.RelCanWrite,
				ObjectType: openfga.TypeIssueRepository,
				ObjectId:   openfga.ObjectIdFromInt(issueVariant.IssueRepositoryId),
			})
			Expect(err).To(BeNil(), "no error should be thrown when adding relation")

			issueVariantHandler = iv.NewIssueVariantHandler(handlerContext, rs)
			newIssueVariant, err := issueVariantHandler.CreateIssueVariant(common.NewAdminContext(), &issueVariant)
			Expect(err).To(BeNil(), "no error should be thrown")
			Expect(newIssueVariant).NotTo(BeNil(), "issueVariant should be returned")
		})
	})
})

var _ = Describe("When updating IssueVariant", Label("app", "UpdateIssueVariant"), func() {
	var (
		db                  *mocks.MockDatabase
		issueVariantHandler iv.IssueVariantHandler
		issueVariant        entity.IssueVariant
		filter              *entity.IssueVariantFilter
		rs                  issue_repository.IssueRepositoryHandler
		handlerContext      common.HandlerContext
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		issueVariant = test.NewFakeIssueVariantEntity(nil)
		first := 10

		var after string

		filter = &entity.IssueVariantFilter{
			Paginated: entity.Paginated{
				First: &first,
				After: &after,
			},
		}
		handlerContext = common.HandlerContext{
			DB:       db,
			EventReg: er,
			Authz:    authz,
		}
		rs = issue_repository.NewIssueRepositoryHandler(handlerContext)
	})

	It("updates issueVariant", func() {
		db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
		db.On("UpdateIssueVariant", &issueVariant).Return(nil)

		issueVariantHandler = iv.NewIssueVariantHandler(handlerContext, rs)
		issueVariant.SecondaryName = "SecretAdvisory"
		filter.Id = []*int64{&issueVariant.Id}
		db.On("GetIssueVariants", mock.Anything, filter, mock.Anything).Return([]entity.IssueVariantResult{
			{
				IssueVariant: &issueVariant,
			},
		}, nil)
		updatedIssueVariant, err := issueVariantHandler.UpdateIssueVariant(
			common.NewAdminContext(),
			&issueVariant,
		)
		Expect(err).To(BeNil(), "no error should be thrown")
		By("setting fields", func() {
			Expect(updatedIssueVariant.SecondaryName).To(BeEquivalentTo(issueVariant.SecondaryName))
			Expect(updatedIssueVariant.Description).To(BeEquivalentTo(issueVariant.Description))
			Expect(
				updatedIssueVariant.IssueRepositoryId,
			).To(BeEquivalentTo(issueVariant.IssueRepositoryId))
			Expect(updatedIssueVariant.IssueId).To(BeEquivalentTo(issueVariant.IssueId))
			Expect(
				updatedIssueVariant.Severity.Cvss.Vector,
			).To(BeEquivalentTo(issueVariant.Severity.Cvss.Vector))
			Expect(
				updatedIssueVariant.Severity.Score,
			).To(BeEquivalentTo(issueVariant.Severity.Score))
			Expect(
				updatedIssueVariant.Severity.Value,
			).To(BeEquivalentTo(issueVariant.Severity.Value))
		})
	})

	Context("when authz is enabled", func() {
		BeforeEach(func() {
			authEnabled := true
			cfg := common.GetTestConfig(authEnabled)
			enableLogs := false
			handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
			handlerContext.Authz.RemoveAllRelations()
		})

		AfterEach(func() {
			authEnabled := false
			cfg := common.GetTestConfig(authEnabled)
			enableLogs := false
			handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
		})

		It("denies the update when the user lacks can_write permission on the issue variant", func() {
			userId := int64(9902)
			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)

			issueVariantHandler = iv.NewIssueVariantHandler(handlerContext, rs)
			_, err := issueVariantHandler.UpdateIssueVariant(common.NewAdminContext(), &issueVariant)

			expectPermissionDenied(err)
		})

		It("allows the update when the user has can_write permission on the issue variant", func() {
			userId := int64(9902)
			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)
			db.On("UpdateIssueVariant", &issueVariant).Return(nil)

			err := handlerContext.Authz.AddRelation(openfga.RelationInput{
				UserType:   openfga.TypeUser,
				UserId:     openfga.UserIdFromInt(userId),
				Relation:   openfga.RelCanWrite,
				ObjectType: openfga.TypeIssueVariant,
				ObjectId:   openfga.ObjectIdFromInt(issueVariant.Id),
			})
			Expect(err).To(BeNil(), "no error should be thrown when adding relation")

			filter.Id = []*int64{&issueVariant.Id}
			db.On("GetIssueVariants", mock.Anything, filter, mock.Anything).Return([]entity.IssueVariantResult{{IssueVariant: &issueVariant}}, nil)

			issueVariantHandler = iv.NewIssueVariantHandler(handlerContext, rs)
			updatedIssueVariant, err := issueVariantHandler.UpdateIssueVariant(common.NewAdminContext(), &issueVariant)
			Expect(err).To(BeNil(), "no error should be thrown")
			Expect(updatedIssueVariant).NotTo(BeNil(), "issueVariant should be returned")
		})
	})
})

var _ = Describe("When deleting IssueVariant", Label("app", "DeleteIssueVariant"), func() {
	var (
		db                  *mocks.MockDatabase
		issueVariantHandler iv.IssueVariantHandler
		id                  int64
		filter              *entity.IssueVariantFilter
		rs                  issue_repository.IssueRepositoryHandler
		handlerContext      common.HandlerContext
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		id = 1
		first := 10

		var after string

		filter = &entity.IssueVariantFilter{
			Paginated: entity.Paginated{
				First: &first,
				After: &after,
			},
		}
		handlerContext = common.HandlerContext{
			DB:       db,
			EventReg: er,
			Authz:    authz,
		}
		rs = issue_repository.NewIssueRepositoryHandler(handlerContext)
	})

	It("deletes issueVariant", func() {
		db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
		db.On("DeleteIssueVariant", id, mock.Anything).Return(nil)

		issueVariantHandler = iv.NewIssueVariantHandler(handlerContext, rs)

		db.On("GetIssueVariants", mock.Anything, filter, mock.Anything).Return([]entity.IssueVariantResult{}, nil)

		err := issueVariantHandler.DeleteIssueVariant(common.NewAdminContext(), id)
		Expect(err).To(BeNil(), "no error should be thrown")

		filter.Id = []*int64{&id}
		issueVariants, err := issueVariantHandler.ListIssueVariants(context.Background(), filter, &entity.ListOptions{})
		Expect(err).To(BeNil(), "no error should be thrown")
		Expect(issueVariants.Elements).To(BeEmpty(), "no error should be thrown")
	})

	Context("when authz is enabled", func() {
		BeforeEach(func() {
			authEnabled := true
			cfg := common.GetTestConfig(authEnabled)
			enableLogs := false
			handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
			handlerContext.Authz.RemoveAllRelations()
		})

		AfterEach(func() {
			authEnabled := false
			cfg := common.GetTestConfig(authEnabled)
			enableLogs := false
			handlerContext.Authz = openfga.NewAuthorizationHandler(cfg, enableLogs)
		})

		It("denies deletion when the user lacks can_write permission on the issue variant", func() {
			userId := int64(9903)
			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)

			issueVariantHandler = iv.NewIssueVariantHandler(handlerContext, rs)
			err := issueVariantHandler.DeleteIssueVariant(common.NewAdminContext(), id)

			expectPermissionDenied(err)
		})

		It("allows deletion when the user has can_write permission on the issue variant", func() {
			userId := int64(9903)
			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{userId}, nil)
			db.On("DeleteIssueVariant", id, mock.Anything).Return(nil)

			err := handlerContext.Authz.AddRelation(openfga.RelationInput{
				UserType:   openfga.TypeUser,
				UserId:     openfga.UserIdFromInt(userId),
				Relation:   openfga.RelCanWrite,
				ObjectType: openfga.TypeIssueVariant,
				ObjectId:   openfga.ObjectIdFromInt(id),
			})
			Expect(err).To(BeNil(), "no error should be thrown when adding relation")

			issueVariantHandler = iv.NewIssueVariantHandler(handlerContext, rs)
			err = issueVariantHandler.DeleteIssueVariant(common.NewAdminContext(), id)
			Expect(err).To(BeNil(), "no error should be thrown")
		})
	})
})
