package handlers

import (
	"net/http"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/models"
	"wealth-warden/internal/services"
	"wealth-warden/pkg/authz"
	"wealth-warden/pkg/utils"
	"wealth-warden/pkg/validators"

	"github.com/gin-gonic/gin"
)

type SettingsHandler struct {
	Service services.SettingsServiceInterface
	v       *validators.GoValidator
}

func NewSettingsHandler(
	service services.SettingsServiceInterface,
	v *validators.GoValidator,
) *SettingsHandler {
	return &SettingsHandler{
		Service: service,
		v:       v,
	}
}

func (h *SettingsHandler) Routes(apiGroup *gin.RouterGroup) {
	apiGroup.GET("", authz.RequireAllMW("access_backoffice"), h.GetGeneralSettings)
	apiGroup.PUT("", authz.RequireAllMW("root_access"), h.UpdateGeneralSettings)
	apiGroup.GET("/users", authz.RequireAllMW("view_data"), h.GetUserSettings)
	apiGroup.GET("/timezones", authz.RequireAllMW("view_data"), h.GetAvailableTimezones)
	apiGroup.GET("/currencies", authz.RequireAllMW("view_data"), h.GetAvailableCurrencies)
	apiGroup.PUT("/users/preferences", authz.RequireAllMW("manage_data"), h.UpdatePreferenceSettings)
	apiGroup.PUT("/users/profile", authz.RequireAllMW(), h.UpdateProfileSettings)
	apiGroup.GET("/receipt-scanning", authz.RequireAllMW("view_data"), h.GetReceiptScanSettings)
	apiGroup.PUT("/receipt-scanning", authz.RequireAllMW("manage_data"), h.UpdateReceiptScanSettings)
	apiGroup.POST("/receipt-scanning/test", authz.RequireAllMW("manage_data"), h.TestReceiptScanConnection)
	// The server calls the URL of a provider, so only admins may point it somewhere.
	apiGroup.PUT("/receipt-scanning/provider", authz.RequireAllMW("access_backoffice"), h.UpdateReceiptScanProvider)
	apiGroup.GET("/vehicle-valuations", authz.RequireAllMW("view_data"), h.GetVehicleValuationSettings)
	apiGroup.PUT("/vehicle-valuations", authz.RequireAllMW("manage_data"), h.UpdateVehicleValuationSettings)
	apiGroup.POST("/vehicle-valuations/test", authz.RequireAllMW("manage_data"), h.TestVehicleValuationConnection)
	apiGroup.PUT("/vehicle-valuations/provider", authz.RequireAllMW("access_backoffice"), h.UpdateVehicleValuationProvider)
}

func (h *SettingsHandler) GetGeneralSettings(c *gin.Context) {
	ctx := c.Request.Context()
	record, err := h.Service.FetchGeneralSettings(ctx)
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.JSON(http.StatusOK, record)
}

func (h *SettingsHandler) UpdateGeneralSettings(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var record models.GeneralSettingsReq
	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.Service.UpdateGeneralSettings(ctx, userID, record); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record updated", "Success", http.StatusOK)
}

func (h *SettingsHandler) GetUserSettings(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	record, err := h.Service.FetchUserSettings(ctx, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.JSON(http.StatusOK, record)
}

func (h *SettingsHandler) GetAvailableTimezones(c *gin.Context) {
	ctx := c.Request.Context()
	tzones, err := h.Service.FetchAvailableTimezones(ctx)
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.JSON(http.StatusOK, tzones)
}

func (h *SettingsHandler) GetAvailableCurrencies(c *gin.Context) {
	ctx := c.Request.Context()
	currencies, err := h.Service.FetchAvailableCurrencies(ctx)
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.JSON(http.StatusOK, currencies)
}

func (h *SettingsHandler) UpdatePreferenceSettings(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var record models.PreferenceSettingsReq
	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.Service.UpdatePreferenceSettings(ctx, userID, record); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record updated", "Success", http.StatusOK)
}

func (h *SettingsHandler) UpdateProfileSettings(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var record models.ProfileSettingsReq
	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.Service.UpdateProfileSettings(ctx, userID, record); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record updated", "Success", http.StatusOK)
}

func (h *SettingsHandler) GetReceiptScanSettings(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	record, err := h.Service.FetchReceiptScanSettings(ctx, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.JSON(http.StatusOK, record)
}

func (h *SettingsHandler) UpdateReceiptScanSettings(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var record models.ReceiptScanSettingsReq
	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.Service.UpdateReceiptScanSettings(ctx, userID, record); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record updated", "Success", http.StatusOK)
}

func (h *SettingsHandler) UpdateReceiptScanProvider(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var record models.ReceiptScanProviderReq
	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.Service.UpdateReceiptScanProvider(ctx, userID, record); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record updated", "Success", http.StatusOK)
}

func (h *SettingsHandler) TestReceiptScanConnection(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var record models.ReceiptScanTestReq
	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.Service.TestReceiptScanConnection(ctx, userID, record); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "The connection works", "Success", http.StatusOK)
}

func (h *SettingsHandler) GetVehicleValuationSettings(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	record, err := h.Service.FetchVehicleValuationSettings(ctx, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.JSON(http.StatusOK, record)
}

func (h *SettingsHandler) UpdateVehicleValuationSettings(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var record models.VehicleValuationSettingsReq
	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.Service.UpdateVehicleValuationSettings(ctx, userID, record); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record updated", "Success", http.StatusOK)
}

func (h *SettingsHandler) UpdateVehicleValuationProvider(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var record models.VehicleValuationProviderReq
	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.Service.UpdateVehicleValuationProvider(ctx, userID, record); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record updated", "Success", http.StatusOK)
}

func (h *SettingsHandler) TestVehicleValuationConnection(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var record models.VehicleValuationTestReq
	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.Service.TestVehicleValuationConnection(ctx, userID, record); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "The connection works", "Success", http.StatusOK)
}
