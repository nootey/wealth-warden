package handlers

import (
	"io"
	"net/http"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/services"
	"wealth-warden/pkg/authz"
	"wealth-warden/pkg/utils"
	"wealth-warden/pkg/webhook"

	"github.com/gin-gonic/gin"
)

type VehicleValuationHandler struct {
	Service services.VehicleValuationServiceInterface
}

func NewVehicleValuationHandler(service services.VehicleValuationServiceInterface) *VehicleValuationHandler {
	return &VehicleValuationHandler{Service: service}
}

func (h *VehicleValuationHandler) Routes(apiGroup *gin.RouterGroup) {
	apiGroup.POST("/sync/:account_id", authz.RequireAllMW("manage_data"), h.StartVehicleValuation)
}

func (h *VehicleValuationHandler) PublicRoutes(apiGroup *gin.RouterGroup) {
	apiGroup.POST("/webhook", h.ReceiveWebhook)
}

func (h *VehicleValuationHandler) ReceiveWebhook(c *gin.Context) {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, webhook.MaxBytes))
	if err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "The webhook could not be read", err))
		return
	}

	if err := h.Service.HandleVehicleValuationWebhook(c.Request.Context(), c.Request.Header, body); err != nil {
		_ = c.Error(err)
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *VehicleValuationHandler) StartVehicleValuation(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	accountID, err := utils.ParseID(c, "account_id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	if err := h.Service.StartVehicleValuation(ctx, userID, accountID); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "The price can take a few minutes", "Price sync started", http.StatusAccepted)
}
