package middleware

import (
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"net"
	"strings"
)

func SubsiteTenant(s *service.SubsiteService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if s == nil {
			c.Next()
			return
		}
		host := strings.ToLower(strings.TrimSuffix(c.Request.Host, "."))
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		site, known, err := s.Resolve(c.Request.Context(), host)
		if err != nil {
			c.AbortWithStatusJSON(404, gin.H{"code": 404, "reason": "SITE_UNAVAILABLE", "message": "Site unavailable"})
			return
		}
		if known {
			scheme := "https"
			if c.Request.TLS == nil && strings.EqualFold(strings.TrimSpace(c.GetHeader("X-Forwarded-Proto")), "http") &&
				(host == "localhost" || host == "127.0.0.1" || host == "::1") {
				scheme = "http"
			}
			ctx := service.WithSubsiteTenant(c.Request.Context(), site)
			ctx = service.WithSubsiteRequestOrigin(ctx, scheme+"://"+host)
			c.Request = c.Request.WithContext(ctx)
		} else {
			c.Request = c.Request.WithContext(service.WithMainSiteTenant(c.Request.Context()))
		}
		c.Next()
	}
}
