package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"wealth-warden/internal/http/handlers"
	"wealth-warden/internal/middleware"
	"wealth-warden/internal/services"
	"wealth-warden/mocks"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"go.uber.org/zap"
)

type VehicleValuationHandlerTestSuite struct {
	suite.Suite
	router      *gin.Engine
	mockService *mocks.MockVehicleValuationServiceInterface
}

func TestVehicleValuationHandlerSuite(t *testing.T) {
	suite.Run(t, new(VehicleValuationHandlerTestSuite))
}

func (suite *VehicleValuationHandlerTestSuite) SetupTest() {
	gin.SetMode(gin.TestMode)
	suite.mockService = mocks.NewMockVehicleValuationServiceInterface(suite.T())
	handler := handlers.NewVehicleValuationHandler(suite.mockService)

	suite.router = gin.New()
	suite.router.Use(middleware.ErrorHandler(zap.NewNop()))
	suite.router.Use(func(c *gin.Context) {
		c.Set("user_id", int64(123))
		c.Next()
	})
	suite.router.POST("/vehicle-valuations/sync/:account_id", handler.StartVehicleValuation)
}

func (suite *VehicleValuationHandlerTestSuite) post(path string) int {
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, nil))
	return w.Code
}

func (suite *VehicleValuationHandlerTestSuite) TestStartVehicleValuation() {
	suite.mockService.On("StartVehicleValuation", mock.Anything, int64(123), int64(7)).Return(nil).Once()
	suite.Equal(http.StatusAccepted, suite.post("/vehicle-valuations/sync/7"))

	suite.mockService.On("StartVehicleValuation", mock.Anything, int64(123), int64(7)).Return(services.ErrVehicleValuationRunning).Once()
	suite.Equal(http.StatusConflict, suite.post("/vehicle-valuations/sync/7"))

	suite.Equal(http.StatusBadRequest, suite.post("/vehicle-valuations/sync/abc"))
}
