// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/sirupsen/logrus"

	authctx "github.com/cloudoperators/heureka/internal/api/graphql/access/context"
	"github.com/cloudoperators/heureka/internal/entity"
	"github.com/cloudoperators/heureka/internal/util"
)

const (
	tokenAuthHeader     string = "X-Service-Authorization"
	tokenAuthMethodName string = "TokenAuthMethod"
)

// NewTokenAuthMethod initialises token-based auth from config.
//
// Secret config options:
//  1. AUTH_TOKEN_SECRETS — comma-separated list, e.g. "newsecret,oldsecret".
//  2. AUTH_TOKEN_SECRET  — single legacy secret, kept for backward compatibility.
//
// During rotation, set AUTH_TOKEN_SECRETS=<new>,<old> so both are accepted, then
// once all scanners use the new secret, drop the old entry for zero-downtime rotation.
func NewTokenAuthMethod(l *logrus.Logger, cfg *util.Config, resolve UserResolver) authMethod {
	var secrets [][]byte

	for _, entry := range strings.Split(cfg.AuthTokenSecrets, ",") {
		if s := strings.TrimSpace(entry); s != "" {
			secrets = append(secrets, []byte(s))
		}
	}

	if cfg.AuthTokenSecret != "" {
		secrets = append(secrets, []byte(cfg.AuthTokenSecret))
	}

	if len(secrets) == 0 {
		return nil
	}

	if resolve == nil {
		l.Fatal("NewTokenAuthMethod: resolve is nil")
	}

	l.WithField("count", len(secrets)).Info("Initializing Token auth")

	return &TokenAuthMethod{logger: l, secrets: secrets, resolve: resolve}
}

type TokenAuthMethod struct {
	logger  *logrus.Logger
	secrets [][]byte
	resolve UserResolver
}

func (tam *TokenAuthMethod) Verify(c *gin.Context) error {
	tokenString, err := getAuthTokenFromHeader(tokenAuthHeader, c)
	if err != nil {
		return verifyError(tokenAuthMethodName, err)
	}

	claims, err := tam.parseTokenWithClaims(tokenString)
	if err != nil {
		return err
	}

	if err = tam.verifyTokenExpiration(claims); err != nil {
		return err
	}

	userId, userType, err := tam.resolve(c.Request.Context(), claims.Subject)
	if err != nil {
		tam.logger.WithError(err).WithField("subject", claims.Subject).Warn("user associated with token not found")
		return verifyError(tokenAuthMethodName, fmt.Errorf("invalid token"))
	}

	if userType != entity.TechnicalUserType {
		tam.logger.WithField("subject", claims.Subject).Warn("user associated with token is not a technical user")
		return verifyError(tokenAuthMethodName, fmt.Errorf("invalid token"))
	}

	authctx.UserNameToContext(c, claims.Subject)
	authctx.UserIdToContext(c, userId)

	return nil
}

func (tam *TokenAuthMethod) parseTokenWithClaims(tokenString string) (*TokenClaims, error) {
	for _, secret := range tam.secrets {
		claims := &TokenClaims{}

		token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
			_, ok := t.Method.(*jwt.SigningMethodHMAC)

			if !ok {
				return nil, fmt.Errorf("invalid JWT signing method")
			}

			return secret, nil
		})

		if err == nil && token.Valid {
			return claims, nil
		}
	}

	tam.logger.Warn("JWT does not match any configured secret")

	return nil, verifyError(tokenAuthMethodName, fmt.Errorf("invalid token"))
}

func (tam *TokenAuthMethod) verifyTokenExpiration(tc *TokenClaims) error {
	if tc.ExpiresAt == nil {
		tam.logger.Warn("missing ExpiresAt in token claims")
		return verifyError(tokenAuthMethodName, fmt.Errorf("invalid token"))
	}

	if tc.ExpiresAt.Before(time.Now()) {
		tam.logger.Warn("expired token")
		return verifyError(tokenAuthMethodName, fmt.Errorf("invalid token"))
	}

	return nil
}
