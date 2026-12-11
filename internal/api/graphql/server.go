// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package graphqlapi

import (
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/cloudoperators/heureka/internal/api/graphql/access/middleware"
	"github.com/cloudoperators/heureka/internal/api/graphql/graph"
	"github.com/cloudoperators/heureka/internal/api/graphql/graph/directive"
	"github.com/cloudoperators/heureka/internal/api/graphql/graph/resolver"
	gqlmiddleware "github.com/cloudoperators/heureka/internal/api/graphql/middleware"
	"github.com/cloudoperators/heureka/internal/app"
	"github.com/cloudoperators/heureka/internal/database"
	"github.com/cloudoperators/heureka/internal/util"
	"github.com/gin-gonic/gin"
	"github.com/oyyblin/gqlgen-depth-limit-extension/depth"
	"golang.org/x/time/rate"
)

type GraphQLAPI struct {
	Server *handler.Server
	App    app.Heureka

	auth         *middleware.Auth
	batchLimiter gqlmiddleware.BatchLimiter
	rateLimiter  *gqlmiddleware.IPRateLimiter
	auditEnable  bool
}

func NewGraphQLAPI(a app.Heureka, db database.Database, cfg util.Config) *GraphQLAPI {
	gqlCfg := resolver.NewResolver(a)
	gqlCfg.Directives.Constraint = directive.Constraint
	server := handler.NewDefaultServer(graph.NewExecutableSchema(gqlCfg))
	server.Use(depth.FixedDepthLimit(cfg.GQLDepthLimit))

	graphQLAPI := GraphQLAPI{
		Server:       server,
		App:          a,
		auth:         middleware.NewAuth(&cfg, middleware.NewDbUserResolver(db), true),
		batchLimiter: gqlmiddleware.NewBatchLimiter(cfg.GQLBatchLimit),
		rateLimiter: gqlmiddleware.NewIPRateLimiter(
			rate.Limit(cfg.GQLHttpRateLimit),
			cfg.GQLHttpRateBurst,
		),
		auditEnable: cfg.AuditRabbitmqEnable,
	}

	return &graphQLAPI
}

func (g *GraphQLAPI) CreateEndpoints(router *gin.Engine) {
	router.Use(g.rateLimiter.Middleware())

	if g.auditEnable {
		router.Use(gqlmiddleware.AuditRequestMiddleware())
	}

	router.Use(g.auth.Middleware())
	router.Use(gqlmiddleware.QueryCounter())
	router.GET("/playground", g.playgroundHandler())
	router.POST("/query", g.graphqlHandler())
}

func (g *GraphQLAPI) graphqlHandler() gin.HandlerFunc {
	g.Server.AroundOperations(g.batchLimiter.Middleware())

	return func(c *gin.Context) {
		g.Server.ServeHTTP(c.Writer, c.Request.WithContext(c.Request.Context()))
	}
}

func (g *GraphQLAPI) playgroundHandler() gin.HandlerFunc {
	h := playground.Handler("GraphQL", "/query")

	return func(c *gin.Context) {
		h.ServeHTTP(c.Writer, c.Request.WithContext(c.Request.Context()))
	}
}
