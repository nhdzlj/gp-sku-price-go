package security

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"gp-sku-price-go/internal/model"
	"gp-sku-price-go/internal/store"
)

const PrincipalContextKey = "principal"

func AuthMiddleware(jwtMgr *JWTManager, db *store.DBStore, cache *store.CacheQuotaStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		apiKey := strings.TrimSpace(c.GetHeader("X-API-Key"))

		var principal *model.UserPrincipal

		if strings.HasPrefix(authHeader, "Bearer ") {
			token := strings.TrimSpace(authHeader[7:])
			if claims, err := jwtMgr.ParseToken(token); err == nil && claims.Subject != "" {
				if cached, ok := cache.GetCachedPrincipalByUsername(claims.Subject); ok {
					principal = cached
				} else if p, err := db.FindPrincipalByUsername(c.Request.Context(), claims.Subject); err == nil {
					cache.SetCachedPrincipal(p)
					principal = p
				}
			}
		} else if apiKey != "" {
			if cached, ok := cache.GetCachedPrincipalByAPIKey(apiKey); ok {
				principal = cached
			} else if p, err := db.FindPrincipalByAPIKey(c.Request.Context(), apiKey); err == nil {
				cache.SetCachedPrincipal(p)
				principal = p
			}
		}

		if principal == nil ||
			principal.User.Status != 1 ||
			(principal.User.ExpireAt != nil && principal.User.ExpireAt.Before(time.Now())) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "未登录或登录已过期"})
			return
		}

		c.Set(PrincipalContextKey, principal)
		c.Next()
	}
}

func CurrentPrincipal(c *gin.Context) *model.UserPrincipal {
	v, ok := c.Get(PrincipalContextKey)
	if !ok {
		return nil
	}
	p, _ := v.(*model.UserPrincipal)
	return p
}

func RequireAnyPerm(perms ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		p := CurrentPrincipal(c)
		if p == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "未授权"})
			return
		}
		for _, perm := range perms {
			if p.PermSet[perm] {
				c.Next()
				return
			}
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "权限不足"})
	}
}
