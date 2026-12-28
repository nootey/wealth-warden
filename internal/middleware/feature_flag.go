package middleware

import (
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/services"

	"github.com/gin-gonic/gin"
)

var errFeatureDisabled = apperr.New(apperr.Forbidden, "This feature is not enabled")

func RequireFeature(s services.FeatureFlagServiceInterface, key string) gin.HandlerFunc {
	return func(c *gin.Context) {
		enabled, err := s.IsEnabled(c.Request.Context(), key, c.GetInt64("user_id"))
		if err == nil && !enabled {
			err = errFeatureDisabled
		}
		if err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}
		c.Next()
	}
}
