package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"wealth-warden/internal/http/handlers"
	"wealth-warden/internal/middleware"
	"wealth-warden/internal/models"
	"wealth-warden/mocks"
	"wealth-warden/pkg/authz"
	"wealth-warden/pkg/validators"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.uber.org/zap"
)

func TestUpdateReceiptScanProvider_NeedsBackofficeAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for perm, status := range map[string]int{
		"access_backoffice": http.StatusOK,
		"manage_data":       http.StatusForbidden,
	} {
		t.Run(perm, func(t *testing.T) {
			svc := mocks.NewMockSettingsServiceInterface(t)
			if status == http.StatusOK {
				svc.On("UpdateReceiptScanProvider", mock.Anything, int64(7), models.ReceiptScanProviderReq{Provider: models.ReceiptScanningProviderInvoicr, URL: "http://localhost:8080"}).Return(nil)
			}

			router := gin.New()
			router.Use(middleware.ErrorHandler(zap.NewNop()))
			router.Use(func(c *gin.Context) {
				c.Set("user_id", int64(7))
				c.Set(authz.CtxPermsKey, map[string]struct{}{perm: {}})
			})
			handlers.NewSettingsHandler(svc, validators.NewValidator()).Routes(router.Group("/settings"))

			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/settings/receipt-scanning/provider", strings.NewReader(`{"provider":"invoicr","url":"http://localhost:8080"}`)))

			assert.Equal(t, status, w.Code)
		})
	}
}

func TestUpdateReceiptScanProvider_RefusesUnknownProvider(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for name, body := range map[string]string{
		"unknown": `{"provider":"other","url":"http://localhost:8080"}`,
		"missing": `{"url":"http://localhost:8080"}`,
	} {
		t.Run(name, func(t *testing.T) {
			router := gin.New()
			router.Use(middleware.ErrorHandler(zap.NewNop()))
			router.Use(func(c *gin.Context) {
				c.Set("user_id", int64(7))
				c.Set(authz.CtxPermsKey, map[string]struct{}{"access_backoffice": {}})
			})
			handlers.NewSettingsHandler(mocks.NewMockSettingsServiceInterface(t), validators.NewValidator()).Routes(router.Group("/settings"))

			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/settings/receipt-scanning/provider", strings.NewReader(body)))

			assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
		})
	}
}

func TestUpdateVehicleValuationProvider_NeedsBackofficeAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for perm, status := range map[string]int{
		"access_backoffice": http.StatusOK,
		"manage_data":       http.StatusForbidden,
	} {
		t.Run(perm, func(t *testing.T) {
			svc := mocks.NewMockSettingsServiceInterface(t)
			if status == http.StatusOK {
				svc.On("UpdateVehicleValuationProvider", mock.Anything, int64(7), models.VehicleValuationProviderReq{Provider: models.VehicleValuationProviderCarPriceEstimator, URL: "http://localhost:9000"}).Return(nil)
			}

			router := gin.New()
			router.Use(middleware.ErrorHandler(zap.NewNop()))
			router.Use(func(c *gin.Context) {
				c.Set("user_id", int64(7))
				c.Set(authz.CtxPermsKey, map[string]struct{}{perm: {}})
			})
			handlers.NewSettingsHandler(svc, validators.NewValidator()).Routes(router.Group("/settings"))

			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/settings/vehicle-valuations/provider", strings.NewReader(`{"provider":"car-price-estimator","url":"http://localhost:9000"}`)))

			assert.Equal(t, status, w.Code)
		})
	}
}
