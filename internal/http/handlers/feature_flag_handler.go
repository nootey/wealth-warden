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

type FeatureFlagHandler struct {
	service services.FeatureFlagServiceInterface
	v       validators.Validator
}

func NewFeatureFlagHandler(
	service services.FeatureFlagServiceInterface,
	v validators.Validator,
) *FeatureFlagHandler {
	return &FeatureFlagHandler{
		service: service,
		v:       v,
	}
}

func (h *FeatureFlagHandler) Routes(ap *gin.RouterGroup) {
	ap.GET("", authz.RequireAllMW("access_backoffice"), h.GetFlags)
	ap.PUT("/:key", authz.RequireAllMW("access_backoffice"), h.UpdateFlag)
}

func (h *FeatureFlagHandler) GetFlags(c *gin.Context) {
	records, err := h.service.FetchAllFlags(c.Request.Context())
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.JSON(http.StatusOK, records)
}

func (h *FeatureFlagHandler) UpdateFlag(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var record models.FeatureFlagReq
	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.service.UpdateFlag(ctx, userID, c.Param("key"), record); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Feature flag updated", "Success", http.StatusOK)
}
