// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package mariadb_test

import (
	"context"
	"database/sql"

	"github.com/cloudoperators/heureka/internal/database/mariadb"
	"github.com/cloudoperators/heureka/internal/database/mariadb/test"
	"github.com/cloudoperators/heureka/internal/entity"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func nstr(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
func nint(i int64) sql.NullInt64   { return sql.NullInt64{Int64: i, Valid: true} }

var _ = Describe("GetSystemicCVERecommendations", Label("database"), func() {
	var (
		db     *mariadb.SqlDatabase
		seeder *test.DatabaseSeeder
	)

	BeforeEach(func() {
		var err error

		db = dbm.NewTestSchema()
		seeder, err = test.NewDatabaseSeeder(dbm.DbConfig())
		Expect(err).To(BeNil(), "Database Seeder Setup should work")
	})

	AfterEach(func() {
		dbm.TestTearDown(db)
	})

	// seedSystemic builds one CVE open on a shared image across several services (distinct regions),
	// plus one service whose match is 'mitigated' (must be excluded). Returns issueId, componentId
	// and the service ids keyed by ccrn.
	seedSystemic := func() (int64, int64, map[string]int64) {
		users := seeder.SeedUsers(1)
		Expect(users).NotTo(BeEmpty())
		userId := users[0].Id

		comp := test.NewFakeComponent()
		comp.CCRN = nstr("base/alpine")
		compId, err := seeder.InsertFakeComponent(comp)
		Expect(err).To(BeNil())

		cv := test.NewFakeComponentVersion()
		cv.ComponentId = nint(compId)
		cvId, err := seeder.InsertFakeComponentVersion(cv)
		Expect(err).To(BeNil())

		iss := test.NewFakeIssue()
		iss.Type = nstr("Vulnerability")
		iss.PrimaryName = nstr("CVE-2024-SYS")
		issueId, err := seeder.InsertFakeIssue(iss)
		Expect(err).To(BeNil())

		svcIds := map[string]int64{}
		mk := func(ccrn, region, rating, status string) {
			svc := test.NewFakeBaseService()
			svc.CCRN = nstr(ccrn)
			svc.Region = nstr(region)
			svcId, err := seeder.InsertFakeBaseService(svc)
			Expect(err).To(BeNil())

			svcIds[ccrn] = svcId

			ci := test.NewFakeComponentInstance()
			ci.ServiceId = nint(svcId)
			ci.ComponentVersionId = nint(cvId)
			ci.Region = nstr(region)
			ciId, err := seeder.InsertFakeComponentInstance(ci)
			Expect(err).To(BeNil())

			im := test.NewFakeIssueMatch()
			im.UserId = userId
			im.IssueId = nint(issueId)
			im.ComponentInstanceId = nint(ciId)
			im.Status = nstr(status)
			im.Rating = nstr(rating)
			_, err = seeder.InsertFakeIssueMatch(im)
			Expect(err).To(BeNil())
		}

		mk("svc-a", "eu-de-1", "High", "new")
		mk("svc-b", "eu-de-1", "Critical", "new")
		mk("svc-c", "eu-de-2", "High", "new")
		mk("svc-d", "eu-de-3", "High", "mitigated") // excluded: not 'new'

		return issueId, compId, svcIds
	}

	It("aggregates distinct affected services per shared image, excluding non-new matches", func() {
		issueId, compId, _ := seedSystemic()
		min := int64(1)

		res, err := db.GetSystemicCVERecommendations(context.TODO(), entity.RecommendationFilter{MinAffectedServices: &min})

		Expect(err).To(BeNil())
		Expect(res).To(HaveLen(1))
		a := res[0]
		Expect(a.IssueId).To(Equal(issueId))
		Expect(a.ComponentId).To(Equal(compId))
		Expect(a.CveName).To(Equal("CVE-2024-SYS"))
		Expect(a.ComponentCCRN).To(Equal("base/alpine"))
		Expect(a.AffectedServicesCount).To(Equal(int64(3)))
		Expect(a.MaxSeverity).To(Equal("Critical"))
		Expect(a.Counts.Total).To(Equal(int64(3)))
		Expect(a.Counts.Critical).To(Equal(int64(1)))
		Expect(a.Counts.High).To(Equal(int64(2)))
		Expect(a.AffectedRegions).To(ConsistOf("eu-de-1", "eu-de-2"))
	})

	It("excludes (service,issue) pairs with an active remediation", func() {
		issueId, _, svcIds := seedSystemic()

		rem := test.NewFakeRemediation()
		rem.Type = nstr("mitigation")
		rem.IssueId = nint(issueId)
		rem.Issue = nstr("CVE-2024-SYS")
		rem.ServiceId = nint(svcIds["svc-a"])
		rem.Service = nstr("svc-a")
		rem.Component = nstr("base/alpine")
		rem.DeletedAt = sql.NullTime{Valid: false}
		rem.ExpirationDate = sql.NullTime{Valid: false} // no expiry => active
		_, err := seeder.InsertFakeRemediation(rem)
		Expect(err).To(BeNil())

		min := int64(1)
		res, err := db.GetSystemicCVERecommendations(context.TODO(), entity.RecommendationFilter{MinAffectedServices: &min})

		Expect(err).To(BeNil())
		Expect(res).To(HaveLen(1))
		Expect(res[0].AffectedServicesCount).To(Equal(int64(2))) // svc-a suppressed
	})

	It("respects the minAffectedServices threshold", func() {
		seedSystemic()

		min := int64(4)

		res, err := db.GetSystemicCVERecommendations(context.TODO(), entity.RecommendationFilter{MinAffectedServices: &min})

		Expect(err).To(BeNil())
		Expect(res).To(BeEmpty())
	})
})

var _ = Describe("GetComponentUpgradeTarget", Label("database"), func() {
	var (
		db     *mariadb.SqlDatabase
		seeder *test.DatabaseSeeder
	)

	BeforeEach(func() {
		var err error

		db = dbm.NewTestSchema()
		seeder, err = test.NewDatabaseSeeder(dbm.DbConfig())
		Expect(err).To(BeNil())
	})

	AfterEach(func() {
		dbm.TestTearDown(db)
	})

	setLatest := func(cvId int64, latest string) {
		_, err := seeder.ExecPreparedNamed(
			`UPDATE ComponentVersion SET componentversion_latest_version = :latest WHERE componentversion_id = :id`,
			map[string]any{"latest": latest, "id": cvId},
		)
		Expect(err).To(BeNil())
	}

	// seedComponentWithLatest creates a component, a vulnerability, and a deployed CV (tag 1.0.0)
	// whose latest_version points at `latest`. Returns componentId, issueId.
	seedComponentWithLatest := func(latest string) (int64, int64) {
		comp := test.NewFakeComponent()
		comp.CCRN = nstr("base/app")
		compId, err := seeder.InsertFakeComponent(comp)
		Expect(err).To(BeNil())

		iss := test.NewFakeIssue()
		iss.Type = nstr("Vulnerability")
		iss.PrimaryName = nstr("CVE-2024-UPG")
		issueId, err := seeder.InsertFakeIssue(iss)
		Expect(err).To(BeNil())

		running := test.NewFakeComponentVersion()
		running.ComponentId = nint(compId)
		running.Version = nstr("1.0.0")
		running.Tag = nstr("1.0.0")
		runningId, err := seeder.InsertFakeComponentVersion(running)
		Expect(err).To(BeNil())

		if latest != "" {
			setLatest(runningId, latest)
		}

		return compId, issueId
	}

	// addCandidate inserts a scanned CV for tag `tag`; when dirty, links it to issueId.
	addCandidate := func(compId, issueId int64, tag string, dirty bool) int64 {
		cand := test.NewFakeComponentVersion()
		cand.ComponentId = nint(compId)
		cand.Version = nstr(tag)
		cand.Tag = nstr(tag)
		candId, err := seeder.InsertFakeComponentVersion(cand)
		Expect(err).To(BeNil())

		if dirty {
			_, err = seeder.InsertFakeComponentVersionIssue(mariadb.ComponentVersionIssueRow{
				ComponentVersionId: nint(candId),
				IssueId:            nint(issueId),
			})
			Expect(err).To(BeNil())
		}

		return candId
	}

	It("reports a scanned, clean newer version as a confirmed fix", func() {
		compId, issueId := seedComponentWithLatest("2.3.1")
		candId := addCandidate(compId, issueId, "2.3.1", false)

		target, err := db.GetComponentUpgradeTarget(context.TODO(), compId, issueId)

		Expect(err).To(BeNil())
		Expect(target.LatestVersion).To(Equal("2.3.1"))
		Expect(target.Scanned).To(BeTrue())
		Expect(target.Clean).To(BeTrue())
		Expect(target.CandidateVersionId).NotTo(BeNil())
		Expect(*target.CandidateVersionId).To(Equal(candId))
	})

	It("reports a scanned newer version that still carries the CVE as not clean", func() {
		compId, issueId := seedComponentWithLatest("2.3.1")
		addCandidate(compId, issueId, "2.3.1", true)

		target, err := db.GetComponentUpgradeTarget(context.TODO(), compId, issueId)

		Expect(err).To(BeNil())
		Expect(target.Scanned).To(BeTrue())
		Expect(target.Clean).To(BeFalse())
	})

	It("reports a newer version with no scanned row as unscanned", func() {
		compId, issueId := seedComponentWithLatest("9.9.9") // no CV tagged 9.9.9 exists

		target, err := db.GetComponentUpgradeTarget(context.TODO(), compId, issueId)

		Expect(err).To(BeNil())
		Expect(target.LatestVersion).To(Equal("9.9.9"))
		Expect(target.Scanned).To(BeFalse())
	})

	It("reports no newer version when latest_version is unset", func() {
		compId, issueId := seedComponentWithLatest("") // latest_version left NULL

		target, err := db.GetComponentUpgradeTarget(context.TODO(), compId, issueId)

		Expect(err).To(BeNil())
		Expect(target.LatestVersion).To(Equal(""))
		Expect(target.Scanned).To(BeFalse())
	})
})
