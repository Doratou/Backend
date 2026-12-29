package middleware

import (
	"errors"
	"strings"

	"github.com/Doratou/Backend/internal/domain/exception"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	"github.com/Doratou/Backend/internal/domain/repository/cache"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
	"github.com/gin-gonic/gin"
)

const (
	authorizationHeaderKey  = "Authorization"
	authorizationTypeBearer = "bearer"
)

// Auth creates a Gin middleware that verifies JWT access tokens on protected routes.
func Auth(tokenMaker jwt.TokenMaker, tokenRepo cache.AuthnTokenRepository, authenticatedHooks ...gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader(authorizationHeaderKey)
		if header == "" {
			respondError(c, exception.ErrMissingToken)
			return
		}

		fields := strings.Fields(header)
		if len(fields) != 2 || !strings.EqualFold(fields[0], authorizationTypeBearer) {
			respondError(c, exception.ErrMissingToken)
			return
		}

		tokenString := fields[1]
		claims, err := tokenMaker.VerifyToken(c.Request.Context(), tokenString)
		if err != nil {
			var appErr *exception.AppError
			if !errors.As(err, &appErr) {
				appErr = exception.ErrTokenInvalid
			}
			respondError(c, appErr)
			return
		}

		if claims.TokenType != jwt.TokenTypeAccess {
			respondError(c, exception.ErrTokenInvalid)
			return
		}

		isBlacklisted, err := tokenRepo.IsBlacklisted(c.Request.Context(), claims.ID)
		if err != nil {
			c.Set(LogErrorKey, err)
			respondError(c, exception.ErrInternal)
			return
		}
		if isBlacklisted {
			respondError(c, exception.ErrTokenRevoked)
			return
		}

		setAuthenticatedUser(c, claims)
		for _, hook := range authenticatedHooks {
			hook(c)
			if c.IsAborted() {
				return
			}
		}
		c.Next()
	}
}

// OptionalAuth creates a Gin middleware that extracts and sets verified JWT claims if an Authorization header
// is present, but allows unauthenticated requests to proceed.
func OptionalAuth(tokenMaker jwt.TokenMaker, tokenRepo cache.AuthnTokenRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader(authorizationHeaderKey)
		if header == "" {
			c.Next()
			return
		}

		fields := strings.Fields(header)
		if len(fields) != 2 || !strings.EqualFold(fields[0], authorizationTypeBearer) {
			c.Next()
			return
		}

		tokenString := fields[1]
		claims, err := tokenMaker.VerifyToken(c.Request.Context(), tokenString)
		if err != nil || claims.TokenType != jwt.TokenTypeAccess {
			c.Next()
			return
		}

		isBlacklisted, err := tokenRepo.IsBlacklisted(c.Request.Context(), claims.ID)
		if err == nil && !isBlacklisted {
			setAuthenticatedUser(c, claims)
		}
		c.Next()
	}
}

func setAuthenticatedUser(c *gin.Context, claims *jwt.Claims) {
	tokencontext.SetClaims(c, claims)
	c.Request = c.Request.WithContext(domainlogger.ContextWithActorUserID(c.Request.Context(), claims.UserID))
}

func respondError(c *gin.Context, appErr *exception.AppError) {
	c.Set(LogErrorCodeKey, appErr.Code)
	c.AbortWithStatusJSON(appErr.HTTPStatus, gin.H{
		"success": false,
		"code":    appErr.Code,
		"error":   appErr.Message,
	})
}
