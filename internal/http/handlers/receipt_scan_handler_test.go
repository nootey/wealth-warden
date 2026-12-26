package handlers_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"wealth-warden/internal/http/handlers"
	"wealth-warden/internal/middleware"
	"wealth-warden/internal/services"
	"wealth-warden/mocks"
	"wealth-warden/pkg/authz"
	"wealth-warden/pkg/invoicr"
	"wealth-warden/pkg/validators"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"go.uber.org/zap"
)

type ReceiptScanHandlerTestSuite struct {
	suite.Suite
	router      *gin.Engine
	mockService *mocks.MockReceiptScanServiceInterface
}

func TestReceiptScanHandlerSuite(t *testing.T) {
	suite.Run(t, new(ReceiptScanHandlerTestSuite))
}

func (suite *ReceiptScanHandlerTestSuite) SetupTest() {
	gin.SetMode(gin.TestMode)
	suite.mockService = mocks.NewMockReceiptScanServiceInterface(suite.T())
	handler := handlers.NewReceiptScanHandler(suite.mockService, validators.NewValidator())

	suite.router = gin.New()
	suite.router.Use(middleware.ErrorHandler(zap.NewNop()))
	suite.router.Use(func(c *gin.Context) {
		c.Set("user_id", int64(123))
		c.Next()
	})
	suite.router.POST("/receipt-scans", handler.StartReceiptScan)
	suite.router.GET("/receipt-scans/:id/photo", handler.GetReceiptScanPhoto)
	suite.router.POST("/receipt-scans/:id/confirm", handler.ConfirmReceiptScan)
}

func (suite *ReceiptScanHandlerTestSuite) upload(field string, size int) *httptest.ResponseRecorder {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile(field, "receipt.jpg")
	suite.Require().NoError(err)
	_, err = file.Write(make([]byte, size))
	suite.Require().NoError(err)
	suite.Require().NoError(form.Close())

	req := httptest.NewRequest(http.MethodPost, "/receipt-scans", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)
	return w
}

func (suite *ReceiptScanHandlerTestSuite) TestStartReceiptScan() {
	suite.mockService.On("StartReceiptScan", mock.Anything, int64(123), mock.MatchedBy(func(photo []byte) bool {
		return len(photo) == invoicr.MaxPhotoBytes
	})).Return(int64(7), nil).Once()

	w := suite.upload("photo", invoicr.MaxPhotoBytes)
	suite.Equal(http.StatusAccepted, w.Code)
	suite.JSONEq(`{"id":7}`, w.Body.String())

	suite.Equal(http.StatusBadRequest, suite.upload("file", 10).Code)

	w = suite.upload("photo", invoicr.MaxPhotoBytes+1<<20)
	suite.Equal(http.StatusUnprocessableEntity, w.Code)
	suite.Contains(w.Body.String(), services.ErrReceiptScanPhotoSize.Message)
}

func (suite *ReceiptScanHandlerTestSuite) TestPhotoIsNotCachedOrSniffed() {
	suite.mockService.On("FetchReceiptScanPhoto", mock.Anything, int64(123), int64(7)).Return([]byte("x"), "image/png", nil)

	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/receipt-scans/7/photo", nil))
	suite.Equal("image/png", w.Header().Get("Content-Type"))
	suite.Equal("nosniff", w.Header().Get("X-Content-Type-Options"))
	suite.Contains(w.Header().Get("Cache-Control"), "no-store")
}

func (suite *ReceiptScanHandlerTestSuite) TestOnlyRootCanTestAnUnsavedURL() {
	settings := mocks.NewMockSettingsServiceInterface(suite.T())
	handler := handlers.NewSettingsHandler(settings, validators.NewValidator())
	send := func(perm, body string) int {
		router := gin.New()
		router.Use(func(c *gin.Context) { c.Set(authz.CtxPermsKey, map[string]struct{}{perm: {}}) })
		router.POST("/test", handler.TestReceiptScanConnection)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(body)))
		return w.Code
	}

	suite.Equal(http.StatusForbidden, send("manage_data", `{"url":"http://internal"}`))

	settings.On("TestReceiptScanConnection", mock.Anything, mock.Anything, mock.Anything).Return(nil).Twice()
	suite.Equal(http.StatusOK, send("manage_data", `{"api_key":"a"}`))
	suite.Equal(http.StatusOK, send("root_access", `{"url":"http://internal","api_key":"a"}`))
}

func (suite *ReceiptScanHandlerTestSuite) TestConfirmRejectsInvalidFields() {
	for _, body := range []string{
		`{"receipt_date":"2026-12-24","amount":"1","currency":"EUR"}`,
		`{"account_id":1,"receipt_date":"24.12.2026","amount":"1","currency":"EUR"}`,
		`{"account_id":1,"receipt_date":"2026-12-24","amount":"1","currency":"EURO"}`,
	} {
		w := httptest.NewRecorder()
		suite.router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/receipt-scans/7/confirm", strings.NewReader(body)))
		suite.Equal(http.StatusUnprocessableEntity, w.Code, body)
	}
}
