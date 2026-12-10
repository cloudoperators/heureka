// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package recommendation_test

import (
	"context"
	"testing"

	"github.com/cloudoperators/heureka/internal/app/common"
	"github.com/cloudoperators/heureka/internal/app/recommendation"
	"github.com/cloudoperators/heureka/internal/entity"
	"github.com/cloudoperators/heureka/internal/mocks"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

func TestRecommendationHandler(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Recommendation Handler Test Suite")
}

func strPtr(s string) *string { return &s }
func i64Ptr(i int64) *int64   { return &i }

var _ = Describe("GetRecommendations", func() {
	var (
		db      *mocks.MockDatabase
		handler recommendation.RecommendationHandler
	)

	BeforeEach(func() {
		db = mocks.NewMockDatabase(GinkgoT())
		handler = recommendation.NewRecommendationHandler(common.HandlerContext{DB: db})
	})

	aggregates := []entity.SystemicCVEAggregate{
		{
			IssueId: 1, CveName: "CVE-2024-0001", ComponentId: 10, ComponentCCRN: "base/alpine",
			MaxSeverity: "High", AffectedServicesCount: 3, AffectedRegions: []string{"eu-de-1"},
			Counts: entity.IssueSeverityCounts{High: 3, Total: 3},
		},
		{
			IssueId: 2, CveName: "CVE-2024-0002", ComponentId: 20, ComponentCCRN: "base/debian",
			MaxSeverity: "Critical", AffectedServicesCount: 5, AffectedRegions: []string{"eu-de-1", "eu-de-2"},
			Counts: entity.IssueSeverityCounts{Critical: 5, Total: 5},
		},
	}

	It("ranks recommendations by severity-weighted blast radius", func() {
		db.EXPECT().GetSystemicCVERecommendations(mock.Anything, mock.Anything).Return(aggregates, nil)
		db.EXPECT().GetComponentUpgradeTarget(mock.Anything, mock.Anything, mock.Anything).Return(entity.ComponentUpgradeTarget{}, nil)

		list, err := handler.GetRecommendations(context.Background(), &entity.RecommendationFilter{})

		Expect(err).To(BeNil())
		Expect(list.TotalCount).To(Equal(int64(2)))
		Expect(list.Recommendations).To(HaveLen(2))
		// CVE-0002: 5 * 8 (Critical) = 40  >  CVE-0001: 3 * 4 (High) = 12
		Expect(list.Recommendations[0].CveName).To(Equal(strPtr("CVE-2024-0002")))
		Expect(list.Recommendations[0].Score).To(Equal(float64(40)))
		Expect(list.Recommendations[1].Score).To(Equal(float64(12)))
	})

	It("builds an actionable, zone-scoped recommendation per shared image", func() {
		db.EXPECT().GetSystemicCVERecommendations(mock.Anything, mock.Anything).Return(aggregates[:1], nil)
		// A newer version exists but isn't scanned yet -> advisory, action still names the zones.
		db.EXPECT().GetComponentUpgradeTarget(mock.Anything, mock.Anything, mock.Anything).
			Return(entity.ComponentUpgradeTarget{LatestVersion: "9.9.9"}, nil)

		list, err := handler.GetRecommendations(context.Background(), &entity.RecommendationFilter{})

		Expect(err).To(BeNil())

		r := list.Recommendations[0]
		Expect(r.Id).To(Equal("systemic_cve:1:10"))
		Expect(r.Kind).To(Equal(entity.RecommendationKindSystemicCVE))
		Expect(r.ComponentCCRN).To(Equal(strPtr("base/alpine")))
		Expect(r.Action).To(ContainSubstring("base/alpine"))
		Expect(r.Action).To(ContainSubstring("eu-de-1"))
		Expect(r.FixStatus).To(Equal(entity.FixStatusUnscannedLatest))
		Expect(r.SuggestedTag).To(Equal(strPtr("9.9.9")))
		Expect(r.AffectedRegions).To(ConsistOf("eu-de-1"))
	})

	It("marks a scanned, clean newer version as a confirmed fix", func() {
		db.EXPECT().GetSystemicCVERecommendations(mock.Anything, mock.Anything).Return(aggregates[:1], nil)
		db.EXPECT().GetComponentUpgradeTarget(mock.Anything, mock.Anything, mock.Anything).
			Return(entity.ComponentUpgradeTarget{LatestVersion: "2.3.1", Scanned: true, Clean: true, CandidateVersionId: i64Ptr(99)}, nil)

		list, err := handler.GetRecommendations(context.Background(), &entity.RecommendationFilter{})

		Expect(err).To(BeNil())

		r := list.Recommendations[0]
		Expect(r.FixStatus).To(Equal(entity.FixStatusFixedInLatest))
		Expect(r.SuggestedTag).To(Equal(strPtr("2.3.1")))
		Expect(r.SuggestedVersionId).To(Equal(i64Ptr(99)))
		Expect(r.Action).To(ContainSubstring("confirmed to clear CVE-2024-0001"))
	})

	It("does not claim a fix when the newer version still ships the CVE", func() {
		db.EXPECT().GetSystemicCVERecommendations(mock.Anything, mock.Anything).Return(aggregates[:1], nil)
		db.EXPECT().GetComponentUpgradeTarget(mock.Anything, mock.Anything, mock.Anything).
			Return(entity.ComponentUpgradeTarget{LatestVersion: "2.3.1", Scanned: true, Clean: false, CandidateVersionId: i64Ptr(99)}, nil)

		list, err := handler.GetRecommendations(context.Background(), &entity.RecommendationFilter{})

		Expect(err).To(BeNil())
		Expect(list.Recommendations[0].FixStatus).To(Equal(entity.FixStatusPresentInLatest))
		Expect(list.Recommendations[0].Action).To(ContainSubstring("still ships"))
	})

	It("honors the limit while reporting the full total count", func() {
		db.EXPECT().GetSystemicCVERecommendations(mock.Anything, mock.Anything).Return(aggregates, nil)
		db.EXPECT().GetComponentUpgradeTarget(mock.Anything, mock.Anything, mock.Anything).Return(entity.ComponentUpgradeTarget{}, nil)

		list, err := handler.GetRecommendations(context.Background(), &entity.RecommendationFilter{Limit: i64Ptr(1)})

		Expect(err).To(BeNil())
		Expect(list.Recommendations).To(HaveLen(1))
		Expect(list.TotalCount).To(Equal(int64(2)))
	})

	It("skips the systemic-CVE rule when only another kind is selected", func() {
		list, err := handler.GetRecommendations(context.Background(), &entity.RecommendationFilter{
			Kind: []*string{strPtr("component_upgrade")},
		})

		Expect(err).To(BeNil())
		Expect(list.Recommendations).To(BeEmpty())
		Expect(list.TotalCount).To(Equal(int64(0)))
		// GetSystemicCVERecommendations must NOT be called — mockery asserts no unexpected calls.
	})
})
