package handlers

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/models"
	"wealth-warden/internal/services"
	"wealth-warden/pkg/authz"
	"wealth-warden/pkg/invoicr"
	"wealth-warden/pkg/utils"
	"wealth-warden/pkg/validators"
	"wealth-warden/pkg/webhook"

	"github.com/gin-gonic/gin"
)

type ReceiptScanHandler struct {
	Service services.ReceiptScanServiceInterface
	v       validators.Validator
}

func NewReceiptScanHandler(
	service services.ReceiptScanServiceInterface,
	v validators.Validator,
) *ReceiptScanHandler {
	return &ReceiptScanHandler{
		Service: service,
		v:       v,
	}
}

func (h *ReceiptScanHandler) Routes(apiGroup *gin.RouterGroup) {
	apiGroup.GET("", authz.RequireAllMW("view_data"), h.GetReceiptScansPaginated)
	apiGroup.GET("/:id", authz.RequireAllMW("view_data"), h.GetReceiptScanByID)
	apiGroup.GET("/:id/photo", authz.RequireAllMW("view_data"), h.GetReceiptScanPhoto)
	apiGroup.POST("", authz.RequireAllMW("manage_data"), h.StartReceiptScan)
	apiGroup.POST("/:id/confirm", authz.RequireAllMW("manage_data"), h.ConfirmReceiptScan)
	apiGroup.POST("/:id/reject", authz.RequireAllMW("manage_data"), h.RejectReceiptScan)
	apiGroup.POST("/:id/retry", authz.RequireAllMW("manage_data"), h.RetryReceiptScan)
	apiGroup.DELETE("/:id", authz.RequireAllMW("manage_data"), h.DeleteReceiptScan)
}

func (h *ReceiptScanHandler) PublicRoutes(apiGroup *gin.RouterGroup) {
	apiGroup.POST("/webhook", h.ReceiveWebhook)
}

func (h *ReceiptScanHandler) GetReceiptScansPaginated(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	p := utils.GetPaginationParams(c.Request.URL.Query())

	records, paginator, err := h.Service.FetchReceiptScansPaginated(ctx, userID, p)
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.JSON(http.StatusOK, models.PaginationResponse{
		RowsPerPage:  paginator.RowsPerPage,
		TotalRecords: paginator.TotalRecords,
		NextCursor:   paginator.NextCursor,
		PrevCursor:   paginator.PrevCursor,
		Data:         records,
	})
}

func (h *ReceiptScanHandler) GetReceiptScanByID(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	record, err := h.Service.FetchReceiptScanByID(ctx, userID, id)
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.JSON(http.StatusOK, record)
}

func (h *ReceiptScanHandler) GetReceiptScanPhoto(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	photo, contentType, err := h.Service.FetchReceiptScanPhoto(ctx, userID, id)
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	c.Data(http.StatusOK, contentType, photo)
}

func (h *ReceiptScanHandler) StartReceiptScan(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	// The extra room is for the form around the photo; the service checks the photo itself.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, invoicr.MaxPhotoBytes+64<<10)

	file, _, err := c.Request.FormFile("photo")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			_ = c.Error(services.ErrReceiptScanPhotoSize)
			return
		}
		_ = c.Error(apperr.Wrap(apperr.Invalid, "A photo is required", err))
		return
	}
	defer func() { _ = file.Close() }()

	photo, err := io.ReadAll(file)
	if err != nil {
		_ = c.Error(err)
		return
	}

	id, err := h.Service.StartReceiptScan(ctx, userID, photo)
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.JSON(http.StatusAccepted, gin.H{"id": id})
}

func (h *ReceiptScanHandler) ReceiveWebhook(c *gin.Context) {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, webhook.MaxBytes))
	if err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "The webhook could not be read", err))
		return
	}

	if err := h.Service.HandleReceiptScanWebhook(c.Request.Context(), c.Request.Header, body); err != nil {
		_ = c.Error(err)
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *ReceiptScanHandler) ConfirmReceiptScan(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	var req models.ReceiptScanConfirmReq
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(req); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	ids, err := h.Service.ConfirmReceiptScan(ctx, userID, id, &req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	message := "Transaction created"
	if len(ids) > 1 {
		message = fmt.Sprintf("%d transactions created", len(ids))
	}
	utils.SuccessMessage(c, message, "Success", http.StatusOK)
}

func (h *ReceiptScanHandler) RejectReceiptScan(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	if err := h.Service.RejectReceiptScan(ctx, userID, id); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Scan rejected", "Success", http.StatusOK)
}

func (h *ReceiptScanHandler) DeleteReceiptScan(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	deleteTransactions := c.Query("delete_transactions") == "true"
	if err := h.Service.DeleteReceiptScan(ctx, userID, id, deleteTransactions); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Scan deleted", "Success", http.StatusOK)
}

func (h *ReceiptScanHandler) RetryReceiptScan(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	if err := h.Service.RetryReceiptScan(ctx, userID, id); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Scan started again", "Success", http.StatusAccepted)
}
