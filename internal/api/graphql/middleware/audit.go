// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package middleware

import (
	"context"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

const auditRequestKey = "auditRequest"

func AuditRequestMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := context.WithValue(
			c.Request.Context(),
			auditRequestKey,
			c.Request,
		)

		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func RequestFromContext(ctx context.Context) (*http.Request, error) {
	r, ok := ctx.Value(auditRequestKey).(*http.Request)
	if !ok {
		return nil, fmt.Errorf("Could not find context from audit middleware")
	}

	return r, nil
}
