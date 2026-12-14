// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package e2e_test

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/cloudoperators/heureka/internal/database/mariadb"
	dbtest "github.com/cloudoperators/heureka/internal/database/mariadb/test"
	e2e_common "github.com/cloudoperators/heureka/internal/e2e/common"
	"github.com/cloudoperators/heureka/internal/entity"
	"github.com/cloudoperators/heureka/internal/server"
	"github.com/cloudoperators/heureka/internal/util"

	"github.com/cloudoperators/heureka/internal/api/graphql/access/test"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Getting access via API", Label("e2e", "TokenAuthorization"), func() {
	var (
		s        *server.Server
		cfg      util.Config
		queryUrl string
		db       *mariadb.SqlDatabase
	)

	BeforeEach(func() {
		db = dbm.NewTestSchemaWithoutMigration()
		cfg = dbm.DbConfig()
		cfg.Port = e2e_common.GetRandomFreePort()
		cfg.AuthTokenSecret = "xxx"
		s = e2e_common.NewRunningServer(cfg)
		queryUrl = fmt.Sprintf("http://localhost:%s/query", cfg.Port)

		// The token auth method resolves the token's subject against a real DB
		// user (middleware.NewDbUserResolver) and additionally requires that
		// user to be a technical user, otherwise authentication returns 401.
		// GenerateJwt signs the subject "testClientName" (test.testClientName).
		seeder, err := dbtest.NewDatabaseSeeder(cfg)
		Expect(err).To(BeNil())

		techUser := dbtest.NewFakeUser()
		techUser.UniqueUserID = sql.NullString{String: "testClientName", Valid: true}
		techUser.Type = sql.NullInt64{Int64: int64(entity.TechnicalUserType), Valid: true}
		_, err = seeder.InsertFakeUser(techUser)
		Expect(err).To(BeNil())
		seeder.CloseDbConnection()
	})

	AfterEach(func() {
		e2e_common.ServerTeardown(s)
		dbm.TestTearDown(db)
	})

	When("trying to access query resource with valid token", func() {
		It("respond with 200", func() {
			token := test.GenerateJwt(test.TokenStringHandler, cfg.AuthTokenSecret, 1*time.Hour)
			resp := test.SendGetRequest(
				queryUrl,
				map[string]string{"X-Service-Authorization": test.WithBearer(token)},
			)
			Expect(resp.StatusCode).To(Equal(200))
		})
	})
	When("trying to access query resource without 'X-Service-Authorization' header", func() {
		It("respond with 401", func() {
			resp := test.SendGetRequest(queryUrl, nil)
			Expect(resp.StatusCode).To(Equal(401))
			test.ExpectErrorMessage(resp, "TokenAuthMethod(no authorization header)")
		})
	})
	When("trying to access query resource with invalid 'X-Service-Authorization' header", func() {
		It("respond with 401", func() {
			resp := test.SendGetRequest(
				queryUrl,
				map[string]string{"X-Service-Authorization": "invalidHeader"},
			)
			Expect(resp.StatusCode).To(Equal(401))
			test.ExpectErrorMessage(resp, "TokenAuthMethod(invalid authorization header)")
		})
	})
	When("trying to access query resource with expired token", func() {
		It("respond with 401", func() {
			token := test.GenerateJwt(test.TokenStringHandler, cfg.AuthTokenSecret, -1*time.Hour)
			resp := test.SendGetRequest(
				queryUrl,
				map[string]string{"X-Service-Authorization": test.WithBearer(token)},
			)
			Expect(resp.StatusCode).To(Equal(401))
			test.ExpectErrorMessage(resp, "TokenAuthMethod(invalid token)")
		})
	})
	When("trying to access query resource with token created using invalid secret", func() {
		It("respond with 401", func() {
			token := test.GenerateJwt(test.TokenStringHandler, "invalidSecret", 1*time.Hour)
			resp := test.SendGetRequest(
				queryUrl,
				map[string]string{"X-Service-Authorization": test.WithBearer(token)},
			)
			Expect(resp.StatusCode).To(Equal(401))
			test.ExpectErrorMessage(resp, "TokenAuthMethod(invalid token)")
		})
	})
	When("trying to access query resource with token created using invalid signing method", func() {
		It("respond with 401", func() {
			token := test.GenerateJwtWithRsaSignature(
				test.TokenStringHandler,
				test.GenerateRsaPrivateKey(),
				1*time.Hour,
			)
			resp := test.SendGetRequest(
				queryUrl,
				map[string]string{"X-Service-Authorization": test.WithBearer(token)},
			)
			Expect(resp.StatusCode).To(Equal(401))
			test.ExpectErrorMessage(resp, "TokenAuthMethod(invalid token)")
		})
	})
	When("trying to access query resource with invalid token", func() {
		It("respond with 401", func() {
			token := test.GenerateJwt(
				test.InvalidTokenStringHandler,
				cfg.AuthTokenSecret,
				1*time.Hour,
			)
			resp := test.SendGetRequest(
				queryUrl,
				map[string]string{"X-Service-Authorization": test.WithBearer(token)},
			)
			Expect(resp.StatusCode).To(Equal(401))
			test.ExpectErrorMessage(resp, "TokenAuthMethod(invalid token)")
		})
	})
})
