// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package comment_test

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/cloudoperators/heureka/internal/app/comment"
	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/event"
	"github.com/cloudoperators/heureka/internal/database/mariadb"
	"github.com/cloudoperators/heureka/internal/entity"
	"github.com/cloudoperators/heureka/internal/entity/test"
	appErrors "github.com/cloudoperators/heureka/internal/errors"
	"github.com/cloudoperators/heureka/internal/mocks"
	"github.com/cloudoperators/heureka/internal/openfga"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	"github.com/stretchr/testify/mock"
)

const enableAuthzLogs = false

var (
	er    event.EventRegistry
	authz openfga.Authorization
)

func TestCommentHandler(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Comment Test Suite")
}

var _ = BeforeSuite(func() {
	authz = openfga.NewAuthorizationHandler(common.GetRevokedAuthzTestConfig(), enableAuthzLogs)
	db := mocks.NewMockDatabase(GinkgoT())
	er = event.NewEventRegistry(db, authz)
})

var _ = Describe("When listing Comments", Label("app", "ListComments"), func() {
	var (
		db             *mocks.MockDatabase
		commentHandler comment.CommentHandler
		filter         *entity.CommentFilter
		options        *entity.ListOptions
		handlerContext common.HandlerContext
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		options = entity.NewListOptions()
		filter = &entity.CommentFilter{
			Paginated: entity.Paginated{
				First: nil,
				After: nil,
			},
		}
		handlerContext = common.HandlerContext{
			DB:       db,
			EventReg: er,
			Authz:    authz,
		}

		db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
	})

	When("the list option includes the totalCount", func() {
		BeforeEach(func() {
			options.ShowTotalCount = true

			db.On("GetComments", mock.Anything, filter, []entity.Order{}).Return([]entity.CommentResult{}, nil)
			db.On("CountComments", mock.Anything, filter).Return(int64(1337), nil)
		})

		It("shows the total count in the results", func() {
			commentHandler = comment.NewCommentHandler(handlerContext)
			res, err := commentHandler.ListComments(context.Background(), filter, options)
			Expect(err).To(BeNil(), "no error should be thrown")
			Expect(*res.TotalCount).Should(BeEquivalentTo(int64(1337)), "return correct TotalCount")
		})
	})

	When("the list option includes the PageInfo", func() {
		BeforeEach(func() {
			options.ShowPageInfo = true
		})

		DescribeTable(
			"pagination information is correct",
			func(pageSize int, dbElements int, resElements int, hasNextPage bool) {
				filter.First = &pageSize
				comments := []entity.CommentResult{}

				for _, c := range test.NNewFakeComments(resElements) {
					cursor, _ := mariadb.EncodeCursor(mariadb.WithComment(c))
					comments = append(comments, entity.CommentResult{
						WithCursor: entity.WithCursor{Value: cursor},
						Comment:    new(c),
					})
				}

				cursors := lo.Map(comments, func(m entity.CommentResult, _ int) string {
					cursor, _ := mariadb.EncodeCursor(mariadb.WithComment(*m.Comment))
					return cursor
				})

				for len(cursors) < dbElements {
					c := test.NewFakeCommentEntity()
					cur, _ := mariadb.EncodeCursor(mariadb.WithComment(c))
					cursors = append(cursors, cur)
				}

				db.On("GetComments", mock.Anything, filter, []entity.Order{}).Return(comments, nil)
				db.On("GetAllCommentCursors", mock.Anything, filter, []entity.Order{}).Return(cursors, nil)

				commentHandler = comment.NewCommentHandler(handlerContext)
				res, err := commentHandler.ListComments(context.Background(), filter, options)
				Expect(err).To(BeNil(), "no error should be thrown")
				Expect(*res.PageInfo.HasNextPage).To(BeEquivalentTo(hasNextPage), "correct hasNextPage indicator")
				Expect(len(res.Elements)).To(BeEquivalentTo(resElements))
				Expect(len(res.PageInfo.Pages)).To(BeEquivalentTo(int(math.Ceil(float64(dbElements)/float64(pageSize)))), "correct number of pages")
			},
			Entry("When pageSize is 1 and the database returns 2 elements", 1, 2, 1, true),
			Entry("When pageSize is 10 and the database returns 9 elements", 10, 9, 9, false),
			Entry("When pageSize is 10 and the database returns 11 elements", 10, 11, 10, true),
		)
	})

	Context("when GetComments fails", func() {
		It("should return an Internal error", func() {
			dbError := errors.New("database connection failed")
			db.On("GetComments", mock.Anything, filter, []entity.Order{}).Return([]entity.CommentResult{}, dbError)

			commentHandler = comment.NewCommentHandler(handlerContext)
			result, err := commentHandler.ListComments(context.Background(), filter, options)

			Expect(result).To(BeNil(), "no result should be returned")
			Expect(err).ToNot(BeNil(), "error should be returned")

			var appErr *appErrors.Error
			Expect(errors.As(err, &appErr)).To(BeTrue(), "should be application error")
			Expect(appErr.Code).To(Equal(appErrors.Internal), "should be Internal error")
			Expect(appErr.Entity).To(Equal("Comments"), "should reference Comments entity")
			Expect(appErr.ID).To(Equal(""), "should have empty ID for list operation")
			Expect(appErr.Op).To(Equal("BaseHandler[...].List"), "should include operation")
			Expect(appErr.Err.Error()).To(ContainSubstring("database connection failed"), "should contain original error")
		})
	})

	Context("when GetAllCommentCursors fails", func() {
		BeforeEach(func() {
			options.ShowPageInfo = true
			filter.First = new(10)
		})

		It("should return an Internal error", func() {
			comments := []entity.CommentResult{}

			for _, c := range test.NNewFakeComments(5) {
				cursor, _ := mariadb.EncodeCursor(mariadb.WithComment(c))
				comments = append(comments, entity.CommentResult{
					WithCursor: entity.WithCursor{Value: cursor},
					Comment:    new(c),
				})
			}

			db.On("GetComments", mock.Anything, filter, []entity.Order{}).Return(comments, nil)

			cursorsError := errors.New("cursor database error")
			db.On("GetAllCommentCursors", mock.Anything, filter, []entity.Order{}).Return([]string{}, cursorsError)

			commentHandler = comment.NewCommentHandler(handlerContext)
			result, err := commentHandler.ListComments(context.Background(), filter, options)

			Expect(result).To(BeNil(), "no result should be returned")
			Expect(err).ToNot(BeNil(), "error should be returned")

			var appErr *appErrors.Error
			Expect(errors.As(err, &appErr)).To(BeTrue(), "should be application error")
			Expect(appErr.Code).To(Equal(appErrors.Internal), "should be Internal error")
			Expect(appErr.Entity).To(Equal("CommentCursors"), "should reference CommentCursors entity")
			Expect(appErr.ID).To(Equal(""), "should have empty ID for list operation")
			Expect(appErr.Op).To(Equal("BaseHandler[...].List"), "should include operation")
		})
	})
})

var _ = Describe("When creating a Comment", Label("app", "CreateComment"), func() {
	var (
		db             *mocks.MockDatabase
		commentHandler comment.CommentHandler
		handlerContext common.HandlerContext
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		handlerContext = common.HandlerContext{
			DB:       db,
			EventReg: er,
			Authz:    authz,
		}
	})

	Context("when the database call succeeds", func() {
		It("returns the created comment", func() {
			newComment := test.NewFakeCommentEntity()
			newComment.CreatedBy = 0
			newComment.UpdatedBy = 0

			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
			db.On("CreateComment", mock.MatchedBy(func(c *entity.Comment) bool {
				return c.IssueMatchId == newComment.IssueMatchId && c.Text == newComment.Text
			})).Return(&newComment, nil)

			commentHandler = comment.NewCommentHandler(handlerContext)
			result, err := commentHandler.CreateComment(context.Background(), &newComment)

			Expect(err).To(BeNil(), "no error should be thrown")
			Expect(result).ToNot(BeNil(), "result should be returned")
			Expect(result.Text).To(Equal(newComment.Text), "text should match")
			Expect(result.IssueMatchId).To(Equal(newComment.IssueMatchId), "issueMatchId should match")
		})
	})

	Context("when the database call fails", func() {
		It("should return an Internal error", func() {
			newComment := test.NewFakeCommentEntity()

			db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
			db.On("CreateComment", mock.Anything).Return((*entity.Comment)(nil), errors.New("database connection failed"))

			commentHandler = comment.NewCommentHandler(handlerContext)
			result, err := commentHandler.CreateComment(context.Background(), &newComment)

			Expect(result).To(BeNil(), "no result should be returned")
			Expect(err).ToNot(BeNil(), "error should be returned")

			var appErr *appErrors.Error

			Expect(errors.As(err, &appErr)).To(BeTrue(), "should be application error")
			Expect(appErr.Code).To(Equal(appErrors.Internal), "should be Internal error")
			Expect(appErr.Entity).To(Equal("Comments"), "should reference Comment entity")
		})
	})
})

var _ = Describe("When authorizing Comments", Label("app", "CommentAuthz"), func() {
	var (
		db             *mocks.MockDatabase
		mockAuthz      *mocks.MockAuthorization
		commentHandler comment.CommentHandler
		handlerContext common.HandlerContext
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		mockAuthz = mocks.NewMockAuthorization(GinkgoT())
		handlerContext = common.HandlerContext{
			DB:       db,
			EventReg: er,
			Authz:    mockAuthz,
		}

		db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
	})

	Context("when creating a comment", func() {
		It("checks can_write on the parent issue match", func() {
			newComment := test.NewFakeCommentEntity()

			mockAuthz.On("CheckPermission", mock.MatchedBy(func(r openfga.RelationInput) bool {
				return r.Relation == openfga.RelCanWrite &&
					r.ObjectType == openfga.TypeIssueMatch &&
					r.ObjectId == openfga.ObjectIdFromInt(newComment.IssueMatchId)
			})).Return(true, nil)
			db.On("CreateComment", mock.Anything).Return(&newComment, nil)

			commentHandler = comment.NewCommentHandler(handlerContext)
			result, err := commentHandler.CreateComment(context.Background(), &newComment)

			Expect(err).To(BeNil(), "no error should be thrown")
			Expect(result).ToNot(BeNil(), "result should be returned")
		})

		It("returns PermissionDenied and does not create the comment when the user lacks can_write", func() {
			newComment := test.NewFakeCommentEntity()

			mockAuthz.On("CheckPermission", mock.Anything).Return(false, nil)

			commentHandler = comment.NewCommentHandler(handlerContext)
			result, err := commentHandler.CreateComment(context.Background(), &newComment)

			Expect(result).To(BeNil(), "no result should be returned")

			var appErr *appErrors.Error
			Expect(errors.As(err, &appErr)).To(BeTrue(), "should be application error")
			Expect(appErr.Code).To(Equal(appErrors.PermissionDenied), "should be PermissionDenied error")
			db.AssertNotCalled(GinkgoT(), "CreateComment", mock.Anything)
		})

		It("returns an Internal error when the permission check fails", func() {
			newComment := test.NewFakeCommentEntity()

			mockAuthz.On("CheckPermission", mock.Anything).Return(false, errors.New("fga unavailable"))

			commentHandler = comment.NewCommentHandler(handlerContext)
			result, err := commentHandler.CreateComment(context.Background(), &newComment)

			Expect(result).To(BeNil(), "no result should be returned")

			var appErr *appErrors.Error
			Expect(errors.As(err, &appErr)).To(BeTrue(), "should be application error")
			Expect(appErr.Code).To(Equal(appErrors.Internal), "should be Internal error")
		})
	})

	Context("when listing comments", func() {
		It("restricts results to issue matches the user can view", func() {
			accessible := []*int64{new(int64(1)), new(int64(2))}
			mockAuthz.On("GetListOfAccessibleObjectIds", mock.Anything, openfga.ObjectType(openfga.TypeIssueMatch)).
				Return(accessible, nil)
			db.On("GetComments", mock.Anything, mock.MatchedBy(func(f *entity.CommentFilter) bool {
				return len(f.IssueMatchId) == 2 && *f.IssueMatchId[0] == 1 && *f.IssueMatchId[1] == 2
			}), mock.Anything).Return([]entity.CommentResult{}, nil)

			commentHandler = comment.NewCommentHandler(handlerContext)
			_, err := commentHandler.ListComments(context.Background(), &entity.CommentFilter{}, entity.NewListOptions())
			Expect(err).To(BeNil(), "no error should be thrown")
		})

		It("intersects a requested issue match filter with the accessible issue matches", func() {
			mockAuthz.On("GetListOfAccessibleObjectIds", mock.Anything, openfga.ObjectType(openfga.TypeIssueMatch)).
				Return([]*int64{new(int64(1))}, nil)
			db.On("GetComments", mock.Anything, mock.MatchedBy(func(f *entity.CommentFilter) bool {
				return len(f.IssueMatchId) == 1 && *f.IssueMatchId[0] == -1
			}), mock.Anything).Return([]entity.CommentResult{}, nil)

			commentHandler = comment.NewCommentHandler(handlerContext)
			_, err := commentHandler.ListComments(
				context.Background(),
				&entity.CommentFilter{IssueMatchId: []*int64{new(int64(99))}},
				entity.NewListOptions(),
			)
			Expect(err).To(BeNil(), "no error should be thrown")
		})
	})
})

var _ = Describe("When listing Comments with restricted access", Label("app", "CommentAuthz"), func() {
	var (
		db             *mocks.MockDatabase
		mockAuthz      *mocks.MockAuthorization
		commentHandler comment.CommentHandler
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		mockAuthz = mocks.NewMockAuthorization(GinkgoT())
		commentHandler = comment.NewCommentHandler(common.HandlerContext{
			DB:       db,
			EventReg: er,
			Authz:    mockAuthz,
		})
	})

	It("returns no comments when the user cannot view any issue match", func() {
		db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
		mockAuthz.On("GetListOfAccessibleObjectIds", mock.Anything, openfga.ObjectType(openfga.TypeIssueMatch)).
			Return([]*int64{new(int64(-1))}, nil)
		db.On("GetComments", mock.Anything, mock.MatchedBy(func(f *entity.CommentFilter) bool {
			return len(f.IssueMatchId) == 1 && *f.IssueMatchId[0] == -1
		}), mock.Anything).Return([]entity.CommentResult{}, nil)

		res, err := commentHandler.ListComments(context.Background(), &entity.CommentFilter{}, entity.NewListOptions())
		Expect(err).To(BeNil(), "no error should be thrown")
		Expect(res.Elements).To(BeEmpty(), "no comments should be returned")
	})

	It("returns an Internal error and does not query comments when the accessible ids lookup fails", func() {
		db.On("GetAllUserIds", mock.Anything, mock.Anything).Return([]int64{}, nil)
		mockAuthz.On("GetListOfAccessibleObjectIds", mock.Anything, mock.Anything).
			Return(nil, errors.New("fga unavailable"))

		res, err := commentHandler.ListComments(context.Background(), &entity.CommentFilter{}, entity.NewListOptions())
		Expect(res).To(BeNil(), "no result should be returned")

		var appErr *appErrors.Error
		Expect(errors.As(err, &appErr)).To(BeTrue(), "should be application error")
		Expect(appErr.Code).To(Equal(appErrors.Internal), "should be Internal error")
		db.AssertNotCalled(GinkgoT(), "GetComments", mock.Anything, mock.Anything, mock.Anything)
	})

	It("returns an Internal error and does not query comments when the current user lookup fails", func() {
		db.On("GetAllUserIds", mock.Anything, mock.Anything).Return(nil, errors.New("db unavailable"))

		res, err := commentHandler.ListComments(context.Background(), &entity.CommentFilter{}, entity.NewListOptions())
		Expect(res).To(BeNil(), "no result should be returned")

		var appErr *appErrors.Error
		Expect(errors.As(err, &appErr)).To(BeTrue(), "should be application error")
		Expect(appErr.Code).To(Equal(appErrors.Internal), "should be Internal error")
		mockAuthz.AssertNotCalled(GinkgoT(), "GetListOfAccessibleObjectIds", mock.Anything, mock.Anything)
		db.AssertNotCalled(GinkgoT(), "GetComments", mock.Anything, mock.Anything, mock.Anything)
	})
})

var _ = Describe("When handling a CreateCommentEvent", Label("app", "OnCommentCreateAuthz"), func() {
	var (
		db        *mocks.MockDatabase
		mockAuthz *mocks.MockAuthorization
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		mockAuthz = mocks.NewMockAuthorization(GinkgoT())
	})

	It("links the comment to its parent issue match", func() {
		c := test.NewFakeCommentEntity()

		mockAuthz.On("AddRelationBulk", []openfga.RelationInput{
			{
				UserType:   openfga.TypeIssueMatch,
				UserId:     openfga.UserIdFromInt(c.IssueMatchId),
				Relation:   openfga.RelIssueMatch,
				ObjectType: openfga.TypeComment,
				ObjectId:   openfga.ObjectIdFromInt(c.Id),
			},
		}).Return(nil).Once()

		comment.OnCommentCreateAuthz(db, &comment.CreateCommentEvent{Comment: &c}, mockAuthz)
	})

	It("does not panic when writing the tuple fails", func() {
		c := test.NewFakeCommentEntity()

		mockAuthz.On("AddRelationBulk", mock.Anything).Return(errors.New("fga unavailable")).Once()

		Expect(func() {
			comment.OnCommentCreateAuthz(db, &comment.CreateCommentEvent{Comment: &c}, mockAuthz)
		}).ToNot(Panic())
	})

	It("writes nothing when triggered with the wrong event type", func() {
		Expect(func() {
			comment.OnCommentCreateAuthz(db, &comment.ListCommentsEvent{}, mockAuthz)
		}).ToNot(Panic())
		mockAuthz.AssertNotCalled(GinkgoT(), "AddRelationBulk", mock.Anything)
	})

	It("writes nothing when the event does not contain a comment", func() {
		Expect(func() {
			comment.OnCommentCreateAuthz(db, &comment.CreateCommentEvent{Comment: nil}, mockAuthz)
			comment.OnCommentCreateAuthz(db, &comment.CreateCommentEvent{Comment: (*entity.Comment)(nil)}, mockAuthz)
			comment.OnCommentCreateAuthz(db, &comment.CreateCommentEvent{Comment: "not a comment"}, mockAuthz)
		}).ToNot(Panic())
		mockAuthz.AssertNotCalled(GinkgoT(), "AddRelationBulk", mock.Anything)
	})
})
