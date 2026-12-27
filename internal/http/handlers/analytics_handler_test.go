package handlers_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/http/handlers"
	"wealth-warden/internal/middleware"
	"wealth-warden/internal/models"
	"wealth-warden/mocks"
	"wealth-warden/pkg/validators"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"go.uber.org/zap"
)

type AnalyticsHandlerTestSuite struct {
	suite.Suite
	router      *gin.Engine
	mockService *mocks.MockAnalyticsServiceInterface
	handler     *handlers.AnalyticsHandler
}

func (suite *AnalyticsHandlerTestSuite) SetupTest() {
	gin.SetMode(gin.TestMode)

	suite.mockService = mocks.NewMockAnalyticsServiceInterface(suite.T())
	suite.handler = handlers.NewAnalyticsHandler(suite.mockService, validators.NewValidator())

	suite.router = gin.New()
	suite.router.Use(middleware.ErrorHandler(zap.NewNop()))

	suite.router.Use(func(c *gin.Context) {
		c.Set("user_id", int64(123))
		c.Next()
	})

	suite.router.GET("/reports/:id/download", suite.handler.DownloadReport)
	suite.router.PUT("/reports/:id", suite.handler.UpdateReport)
	suite.router.GET("/networth", suite.handler.NetWorthChart)
	suite.router.GET("/cashflow", suite.handler.GetYearlyCashFlowBreakdown)
	suite.router.GET("/categories", suite.handler.GetMonthlyCategoryBreakdown)
	suite.router.GET("/year-in-review", suite.handler.GetYearInReview)
}

func (suite *AnalyticsHandlerTestSuite) TearDownTest() {
	suite.mockService.AssertExpectations(suite.T())
}

func (suite *AnalyticsHandlerTestSuite) download(returned error) *httptest.ResponseRecorder {
	suite.mockService.On("DownloadReport", mock.Anything, int64(7), int64(123)).
		Return(nil, "", returned)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/reports/7/download", nil)
	suite.router.ServeHTTP(w, req)
	return w
}

func (suite *AnalyticsHandlerTestSuite) TestDownloadReport_NotReady() {
	w := suite.download(apperr.New(apperr.Conflict, "report is not ready for download"))

	suite.Equal(http.StatusConflict, w.Code)

	var response map[string]any
	suite.Require().NoError(json.Unmarshal(w.Body.Bytes(), &response))
	suite.Equal("report is not ready for download", response["message"])
}

// the file path used to reach the client through err.Error()
func (suite *AnalyticsHandlerTestSuite) TestDownloadReport_MissingFileHidesPath() {
	w := suite.download(errors.New("open /srv/wealth-warden/reports/7.xlsx: no such file or directory"))

	suite.Equal(http.StatusInternalServerError, w.Code)
	suite.NotContains(w.Body.String(), "/srv/wealth-warden")

	var response map[string]any
	suite.Require().NoError(json.Unmarshal(w.Body.Bytes(), &response))
	suite.Equal(apperr.GenericMessage, response["message"])
}

func (suite *AnalyticsHandlerTestSuite) updateReport(name, description string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPut, "/reports/7", strings.NewReader(`{"name":"`+name+`","description":"`+description+`"}`))
	suite.router.ServeHTTP(w, req)
	return w
}

func (suite *AnalyticsHandlerTestSuite) TestUpdateReport_TrimsInput() {
	suite.mockService.On("UpdateReport", mock.Anything, int64(123), int64(7), models.ReportReq{Name: "Rent", Description: "note"}).Return(nil)

	suite.Equal(http.StatusOK, suite.updateReport("  Rent ", " note ").Code)
}

func (suite *AnalyticsHandlerTestSuite) TestUpdateReport_InvalidInput() {
	cases := map[string][2]string{
		"blank name":           {"   ", ""},
		"too long name":        {strings.Repeat("a", 256), ""},
		"too long description": {"Rent", strings.Repeat("a", 501)},
	}
	for name, input := range cases {
		suite.Run(name, func() {
			suite.Equal(http.StatusUnprocessableEntity, suite.updateReport(input[0], input[1]).Code)
		})
	}
}

func (suite *AnalyticsHandlerTestSuite) TestNetWorthChart_BadAccountParam() {
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/networth?account=abc", nil)
	suite.router.ServeHTTP(w, req)

	suite.Equal(http.StatusBadRequest, w.Code)

	var response map[string]any
	suite.Require().NoError(json.Unmarshal(w.Body.Bytes(), &response))
	suite.Equal("Invalid query parameters", response["message"])
}

// an unvalidated year used to fall through as 0 and return an empty chart
func (suite *AnalyticsHandlerTestSuite) TestGetYearlyCashFlowBreakdown_YearIsChecked() {
	cases := map[string]struct {
		url  string
		code int
	}{
		"missing": {"/cashflow", http.StatusUnprocessableEntity},
		"garbage": {"/cashflow?year=abc", http.StatusBadRequest},
		"range":   {"/cashflow?year=12", http.StatusUnprocessableEntity},
	}

	for name, tc := range cases {
		suite.Run(name, func() {
			w := httptest.NewRecorder()
			req, _ := http.NewRequest(http.MethodGet, tc.url, nil)
			suite.router.ServeHTTP(w, req)

			suite.Equal(tc.code, w.Code)
		})
	}
}

func (suite *AnalyticsHandlerTestSuite) TestGetYearlyCashFlowBreakdown_BindsQuery() {
	account := int64(5)
	suite.mockService.On("GetYearlyCashFlowBreakdown", mock.Anything, int64(123), 2024, &account, true).
		Return(nil, nil)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/cashflow?year=2024&account=5", nil)
	suite.router.ServeHTTP(w, req)

	suite.Equal(http.StatusOK, w.Code)
}

func (suite *AnalyticsHandlerTestSuite) TestGetYearlyCashFlowBreakdown_CheckingOnlyCanBeTurnedOff() {
	suite.mockService.On("GetYearlyCashFlowBreakdown", mock.Anything, int64(123), 2024, (*int64)(nil), false).
		Return(nil, nil)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/cashflow?year=2024&checking_only=false", nil)
	suite.router.ServeHTTP(w, req)

	suite.Equal(http.StatusOK, w.Code)
}

// years arrives as one comma-separated value and selects the multi-year path
func (suite *AnalyticsHandlerTestSuite) TestGetMonthlyCategoryBreakdown_CSVYears() {
	suite.mockService.On("GetCategoryUsageForYears", mock.Anything, int64(123), []int{2023, 2024}, "income", (*int64)(nil), (*int64)(nil), true).
		Return(nil, nil)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/categories?years=2023,2024&class=income&percent=true", nil)
	suite.router.ServeHTTP(w, req)

	suite.Equal(http.StatusOK, w.Code)
}

func (suite *AnalyticsHandlerTestSuite) TestGetMonthlyCategoryBreakdown_YearOrYearsRequired() {
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/categories", nil)
	suite.router.ServeHTTP(w, req)

	suite.Equal(http.StatusUnprocessableEntity, w.Code)
}

func (suite *AnalyticsHandlerTestSuite) TestGetYearInReview_CheckingOnlyByDefault() {
	suite.mockService.On("GetYearInReview", mock.Anything, int64(123), 2025, true).
		Return(nil, nil)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/year-in-review?year=2025", nil)
	suite.router.ServeHTTP(w, req)

	suite.Equal(http.StatusOK, w.Code)
}

func (suite *AnalyticsHandlerTestSuite) TestGetYearInReview_CheckingOnlyCanBeTurnedOff() {
	suite.mockService.On("GetYearInReview", mock.Anything, int64(123), 2025, false).
		Return(nil, nil)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/year-in-review?year=2025&checking_only=false", nil)
	suite.router.ServeHTTP(w, req)

	suite.Equal(http.StatusOK, w.Code)
}

func (suite *AnalyticsHandlerTestSuite) TestGetYearInReview_YearIsRequired() {
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/year-in-review", nil)
	suite.router.ServeHTTP(w, req)

	suite.Equal(http.StatusUnprocessableEntity, w.Code)
}

func TestAnalyticsHandlerTestSuite(t *testing.T) {
	suite.Run(t, new(AnalyticsHandlerTestSuite))
}
