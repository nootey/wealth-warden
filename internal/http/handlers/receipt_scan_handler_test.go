package handlers_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/http/handlers"
	"wealth-warden/internal/middleware"
	"wealth-warden/internal/services"
	"wealth-warden/mocks"
	"wealth-warden/pkg/invoicr"
	"wealth-warden/pkg/validators"
	"wealth-warden/pkg/webhook"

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
	handler.PublicRoutes(suite.router.Group("/receipt-scans"))
	suite.router.GET("/receipt-scans/:id/photo", handler.GetReceiptScanPhoto)
	suite.router.POST("/receipt-scans/:id/confirm", handler.ConfirmReceiptScan)
	suite.router.DELETE("/receipt-scans/:id", handler.DeleteReceiptScan)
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

func (suite *ReceiptScanHandlerTestSuite) TestReceiveWebhook() {
	send := func(body string) int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/receipt-scans/webhook", strings.NewReader(body))
		req.Header.Set("Webhook-Id", "dlv-1")
		suite.router.ServeHTTP(w, req)
		return w.Code
	}
	signed := mock.MatchedBy(func(h http.Header) bool { return h.Get("Webhook-Id") == "dlv-1" })
	suite.mockService.On("HandleReceiptScanWebhook", mock.Anything, signed, []byte("known")).Return(nil).Once()
	suite.mockService.On("HandleReceiptScanWebhook", mock.Anything, signed, []byte("unknown")).
		Return(apperr.New(apperr.Unavailable, "not yet")).Once()

	suite.Equal(http.StatusNoContent, send("known"))
	suite.Equal(http.StatusServiceUnavailable, send("unknown"))
	suite.Equal(http.StatusBadRequest, send(strings.Repeat("x", webhook.MaxBytes+1)))
}

func (suite *ReceiptScanHandlerTestSuite) TestPhotoIsNotCachedOrSniffed() {
	suite.mockService.On("FetchReceiptScanPhoto", mock.Anything, int64(123), int64(7)).Return([]byte("x"), "image/png", nil)

	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/receipt-scans/7/photo", nil))
	suite.Equal("image/png", w.Header().Get("Content-Type"))
	suite.Equal("nosniff", w.Header().Get("X-Content-Type-Options"))
	suite.Contains(w.Header().Get("Cache-Control"), "no-store")
}

func (suite *ReceiptScanHandlerTestSuite) TestDeleteKeepsTheTransactionsByDefault() {
	for query, deleteTransactions := range map[string]bool{
		"": false, "?delete_transactions=false": false, "?delete_transactions=true": true,
	} {
		suite.mockService.On("DeleteReceiptScan", mock.Anything, int64(123), int64(7), deleteTransactions).Return(nil).Once()

		w := httptest.NewRecorder()
		suite.router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/receipt-scans/7"+query, nil))
		suite.Equal(http.StatusOK, w.Code, query)
	}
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
