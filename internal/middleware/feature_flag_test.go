package middleware_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"wealth-warden/internal/middleware"
	"wealth-warden/mocks"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.uber.org/zap"
)

func TestRequireFeature(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name    string
		enabled bool
		err     error
		status  int
	}{
		{"enabled", true, nil, http.StatusOK},
		{"disabled", false, nil, http.StatusForbidden},
		{"lookup fails", false, errors.New("db down"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := mocks.NewMockFeatureFlagServiceInterface(t)
			svc.On("IsEnabled", mock.Anything, "some_feature", int64(7)).Return(tc.enabled, tc.err)

			router := gin.New()
			router.Use(middleware.ErrorHandler(zap.NewNop()))
			router.Use(func(c *gin.Context) { c.Set("user_id", int64(7)) })
			reached := false
			router.GET("/", middleware.RequireFeature(svc, "some_feature"), func(c *gin.Context) {
				reached = true
				c.Status(http.StatusOK)
			})

			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))

			assert.Equal(t, tc.status, w.Code)
			assert.Equal(t, tc.enabled, reached)
		})
	}
}
