package handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/models"
	"wealth-warden/internal/services"
	"wealth-warden/pkg/authz"
	"wealth-warden/pkg/utils"
	"wealth-warden/pkg/validators"

	"github.com/gin-gonic/gin"
)

type TransactionHandler struct {
	Service services.TransactionServiceInterface
	v       validators.Validator
}

func NewTransactionHandler(
	service services.TransactionServiceInterface,
	v validators.Validator,
) *TransactionHandler {
	return &TransactionHandler{
		Service: service,
		v:       v,
	}
}

func (h *TransactionHandler) Routes(ap *gin.RouterGroup) {
	ap.GET("", authz.RequireAllMW("view_data"), h.GetTransactionsPaginated)
	ap.GET(":id", authz.RequireAllMW("view_data"), h.GetTransactionByID)
	ap.PUT("", authz.RequireAllMW("manage_data"), h.InsertTransaction)
	ap.PUT("/bulk", authz.RequireAllMW("manage_data"), h.BulkInsertTransactions)
	ap.PUT("/:id", authz.RequireAllMW("manage_data"), h.UpdateTransaction)
	ap.DELETE("/:id", authz.RequireAllMW("manage_data"), h.DeleteTransaction)
	ap.POST("/bulk", authz.RequireAllMW("manage_data"), h.BulkTransactions)
	ap.GET("transfers", authz.RequireAllMW("view_data"), h.GetTransfersPaginated)
	ap.PUT("transfers", authz.RequireAllMW("manage_data"), h.InsertTransfer)
	ap.PATCH("transfers/:id", authz.RequireAllMW("manage_data"), h.UpdateTransfer)
	ap.DELETE("transfers/:id", authz.RequireAllMW("manage_data"), h.DeleteTransfer)
	ap.POST("/restore", authz.RequireAllMW("manage_data"), h.RestoreTransaction)
	ap.GET("categories", authz.RequireAllMW("view_data"), h.GetCategories)
	ap.GET("categories/:id", authz.RequireAllMW("view_data"), h.GetCategoryByID)
	ap.PUT("categories", authz.RequireAllMW("manage_data"), h.InsertCategory)
	ap.POST("categories/seed-defaults", authz.RequireAllMW("manage_data"), h.SeedDefaultCategories)
	ap.PUT("categories/:id", authz.RequireAllMW("manage_data"), h.UpdateCategory)
	ap.DELETE("categories/:id", authz.RequireAllMW("manage_data"), h.DeleteCategory)
	ap.GET("categories/groups", authz.RequireAllMW("view_data"), h.GetCategoryGroups)
	ap.GET("categories/groups/all", authz.RequireAllMW("view_data"), h.GetCategoriesWithGroups)
	ap.GET("categories/groups/:id", authz.RequireAllMW("view_data"), h.GetCategoryGroupByID)
	ap.PUT("categories/groups", authz.RequireAllMW("manage_data"), h.InsertCategoryGroup)
	ap.PUT("categories/groups/:id", authz.RequireAllMW("manage_data"), h.UpdateCategoryGroup)
	ap.DELETE("categories/groups/:id", authz.RequireAllMW("manage_data"), h.DeleteCategoryGroup)
	ap.POST("categories/merge", authz.RequireAllMW("manage_data"), h.MergeCategories)
	ap.POST("categories/restore", authz.RequireAllMW("manage_data"), h.RestoreCategory)
	ap.POST("categories/restore/name", authz.RequireAllMW("manage_data"), h.RestoreCategoryName)
	ap.GET("templates", authz.RequireAllMW("view_data"), h.GetTransactionTemplatesPaginated)
	ap.GET("templates/:id", authz.RequireAllMW("view_data"), h.GetTransactionTemplateByID)
	ap.GET("templates/count", authz.RequireAllMW("view_data"), h.GetTransactionTemplateCount)
	ap.GET("templates/summary", authz.RequireAllMW("view_data"), h.GetTransactionTemplateSummary)
	ap.PUT("templates", authz.RequireAllMW("manage_data"), h.InsertTransactionTemplate)
	ap.PUT("templates/:id", authz.RequireAllMW("manage_data"), h.UpdateTransactionTemplate)
	ap.PATCH("templates/:id/name", authz.RequireAllMW("manage_data"), h.RenameTransactionTemplate)
	ap.POST("templates/:id/active", authz.RequireAllMW("manage_data"), h.ToggleTransactionTemplateActiveState)
	ap.POST("templates/:id/execute", authz.RequireAllMW("manage_data"), h.ExecuteTransactionTemplateEarly)
	ap.DELETE("templates/:id", authz.RequireAllMW("manage_data"), h.DeleteTransactionTemplate)
}

func (h *TransactionHandler) GetTransactionsPaginated(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	qp := c.Request.URL.Query()
	p := utils.GetPaginationParams(qp)
	includeDeleted := strings.EqualFold(qp.Get("include_deleted"), "true")

	accountIDStr := qp.Get("account_id")
	var accountID *int64
	if accountIDStr != "" {
		id, err := strconv.ParseInt(accountIDStr, 10, 64)
		if err != nil {
			_ = c.Error(apperr.Wrap(apperr.Invalid, "account id must be a valid integer", err))
			return
		}
		accountID = &id
	}

	records, totals, paginator, err := h.Service.FetchTransactionsPaginated(ctx, userID, p, includeDeleted, accountID)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response := gin.H{
		"rows_per_page": paginator.RowsPerPage,
		"total_records": paginator.TotalRecords,
		"next_cursor":   paginator.NextCursor,
		"prev_cursor":   paginator.PrevCursor,
		"data":          gin.H{"records": records, "totals": totals},
	}

	c.JSON(http.StatusOK, response)
}

func (h *TransactionHandler) GetTransfersPaginated(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")
	qp := c.Request.URL.Query()
	p := utils.GetPaginationParams(qp)
	includeDeleted := strings.EqualFold(qp.Get("include_deleted"), "true")

	var accountID *int64
	if accIDStr := qp.Get("account_id"); accIDStr != "" {
		if id, err := strconv.ParseInt(accIDStr, 10, 64); err == nil {
			accountID = &id
		}
	}

	records, paginator, err := h.Service.FetchTransfersPaginated(ctx, userID, p, includeDeleted, accountID)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response := gin.H{
		"rows_per_page": paginator.RowsPerPage,
		"total_records": paginator.TotalRecords,
		"next_cursor":   paginator.NextCursor,
		"prev_cursor":   paginator.PrevCursor,
		"data":          records,
	}

	c.JSON(http.StatusOK, response)
}

func (h *TransactionHandler) GetTransactionByID(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	queryParams := c.Request.URL.Query()
	includeDeleted := strings.EqualFold(queryParams.Get("deleted"), "true")

	record, err := h.Service.FetchTransactionByID(ctx, userID, id, includeDeleted)
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.JSON(http.StatusOK, record)
}

func (h *TransactionHandler) GetCategories(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	q := c.Request.URL.Query()
	includeDeleted := strings.EqualFold(q.Get("deleted"), "true")

	records, err := h.Service.FetchAllCategories(ctx, userID, includeDeleted)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, records)
}

func (h *TransactionHandler) GetCategoryByID(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	q := c.Request.URL.Query()
	includeDeleted := strings.EqualFold(q.Get("deleted"), "true")

	records, err := h.Service.FetchCategoryByID(ctx, userID, id, includeDeleted)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, records)
}

func (h *TransactionHandler) InsertTransaction(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var record *models.TransactionReq

	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	result, err := h.Service.InsertTransaction(ctx, userID, record)
	if err != nil {
		_ = c.Error(err)
		return
	}

	if result.IsDuplicate {
		utils.SuccessMessage(c, "Request already processed", "Already recorded", http.StatusAlreadyReported)
		return
	}

	utils.SuccessMessage(c, "Record created", "Success", http.StatusOK)
}

func (h *TransactionHandler) InsertTransfer(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var record *models.TransferReq

	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	result, err := h.Service.InsertTransfer(ctx, userID, record)
	if err != nil {
		_ = c.Error(err)
		return
	}

	if result.IsDuplicate {
		utils.SuccessMessage(c, "Request already processed", "Already recorded", http.StatusAlreadyReported)
		return
	}

	utils.SuccessMessage(c, "Record created", "Success", http.StatusOK)
}

func (h *TransactionHandler) UpdateTransfer(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	var record *models.UpdateTransferReq
	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.Service.UpdateTransfer(ctx, userID, id, record); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record updated", "Success", http.StatusOK)
}

func (h *TransactionHandler) InsertCategory(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var record *models.CategoryReq

	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	_, err := h.Service.InsertCategory(ctx, userID, record)
	if err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record created", "Success", http.StatusOK)
}

func (h *TransactionHandler) SeedDefaultCategories(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	created, err := h.Service.SeedDefaultCategories(ctx, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}

	message := "No new default categories to add"
	switch created {
	case 0:
	case 1:
		message = "Added 1 default category"
	default:
		message = fmt.Sprintf("Added %d default categories", created)
	}

	utils.SuccessMessage(c, message, "Success", http.StatusOK)
}

func (h *TransactionHandler) UpdateTransaction(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	var record *models.TransactionReq

	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	_, err = h.Service.UpdateTransaction(ctx, userID, id, record)
	if err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record updated", "Success", http.StatusOK)
}

func (h *TransactionHandler) UpdateCategory(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	var record *models.CategoryReq

	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	_, err = h.Service.UpdateCategory(ctx, userID, id, record)
	if err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record updated", "Success", http.StatusOK)
}

func (h *TransactionHandler) DeleteTransaction(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	if err := h.Service.DeleteTransaction(ctx, userID, id); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record deleted", "Success", http.StatusOK)
}

func (h *TransactionHandler) BulkTransactions(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var req models.BulkTransactionReq

	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(req); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	result, err := h.Service.BulkOperateTransactions(ctx, userID, &req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	msg := fmt.Sprintf("%d transaction(s) updated", result.Processed)
	if req.Action == models.BulkActionDelete {
		msg = fmt.Sprintf("%d transaction(s) deleted", result.Processed)
	}
	if result.Skipped > 0 {
		msg = fmt.Sprintf("%s, %d skipped", msg, result.Skipped)
	}

	utils.SuccessMessage(c, msg, "Success", http.StatusOK)
}

func (h *TransactionHandler) BulkInsertTransactions(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var req models.BulkInsertTransactionReq

	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(req); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	result, err := h.Service.BulkInsertTransactions(ctx, userID, &req)
	if err != nil {
		_ = c.Error(err)
		return
	}

	if result.Processed == 0 {
		utils.SuccessMessage(c, "Request already processed", "Already recorded", http.StatusAlreadyReported)
		return
	}

	msg := fmt.Sprintf("%d transaction(s) created", result.Processed)
	if result.Skipped > 0 {
		msg = fmt.Sprintf("%s, %d already recorded", msg, result.Skipped)
	}

	utils.SuccessMessage(c, msg, "Success", http.StatusOK)
}

func (h *TransactionHandler) DeleteTransfer(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	if err := h.Service.DeleteTransfer(ctx, userID, id); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record deleted", "Success", http.StatusOK)
}

func (h *TransactionHandler) MergeCategories(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var req models.MergeReq

	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(req); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.Service.QueueCategoryMerge(ctx, userID, req.SourceID, req.DestinationID); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Merge queued", "Success", http.StatusOK)
}

func (h *TransactionHandler) DeleteCategory(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	if err := h.Service.DeleteCategory(ctx, userID, id); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record deleted", "Success", http.StatusOK)
}

func (h *TransactionHandler) RestoreTransaction(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var req models.TrRestoreReq

	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(req); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.Service.RestoreTransaction(ctx, userID, req.ID); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record restored", "Success", http.StatusOK)
}

func (h *TransactionHandler) RestoreCategory(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var req models.TrRestoreReq

	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(req); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.Service.RestoreCategory(ctx, userID, req.ID); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record restored", "Success", http.StatusOK)
}

func (h *TransactionHandler) RestoreCategoryName(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var req models.TrRestoreReq

	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(req); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.Service.RestoreCategoryName(ctx, userID, req.ID); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record restored", "Success", http.StatusOK)
}

func (h *TransactionHandler) GetTransactionTemplatesPaginated(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	qp := c.Request.URL.Query()
	p := utils.GetPaginationParams(qp)
	templateType := qp.Get("template_type")
	includeInactive := strings.EqualFold(qp.Get("include_inactive"), "true")

	records, paginator, err := h.Service.FetchTransactionTemplatesPaginated(ctx, userID, p, templateType, includeInactive)
	if err != nil {
		_ = c.Error(err)
		return
	}

	response := gin.H{
		"rows_per_page": paginator.RowsPerPage,
		"total_records": paginator.TotalRecords,
		"next_cursor":   paginator.NextCursor,
		"prev_cursor":   paginator.PrevCursor,
		"data":          records,
	}

	c.JSON(http.StatusOK, response)
}

func (h *TransactionHandler) GetTransactionTemplateByID(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	record, err := h.Service.FetchTransactionTemplateByID(ctx, userID, id)
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.JSON(http.StatusOK, record)
}

func (h *TransactionHandler) InsertTransactionTemplate(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var record *models.TransactionTemplateReq

	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	_, err := h.Service.InsertTransactionTemplate(ctx, userID, record)
	if err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record created", "Success", http.StatusOK)
}

func (h *TransactionHandler) UpdateTransactionTemplate(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	var record *models.TransactionTemplateReq

	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	_, err = h.Service.UpdateTransactionTemplate(ctx, userID, id, record)
	if err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record updated", "Success", http.StatusOK)
}

func (h *TransactionHandler) RenameTransactionTemplate(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	var body models.RenameTemplateReq
	if err := c.ShouldBindJSON(&body); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(body); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	if err := h.Service.RenameTransactionTemplate(ctx, userID, id, body.Name); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record renamed", "Success", http.StatusOK)
}

func (h *TransactionHandler) ToggleTransactionTemplateActiveState(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	if err := h.Service.ToggleTransactionTemplateActiveState(ctx, userID, id); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "State toggled", "Success", http.StatusOK)
}

func (h *TransactionHandler) ExecuteTransactionTemplateEarly(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	if err := h.Service.ExecuteTemplateEarly(ctx, userID, id); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Template executed", "Success", http.StatusOK)
}

func (h *TransactionHandler) DeleteTransactionTemplate(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	if err := h.Service.DeleteTransactionTemplate(ctx, userID, id); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record deleted", "Success", http.StatusOK)
}

func (h *TransactionHandler) GetTransactionTemplateCount(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	templateType := c.Query("template_type")
	record, err := h.Service.GetTransactionTemplateCount(ctx, userID, templateType)
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.JSON(http.StatusOK, record)
}

func (h *TransactionHandler) GetTransactionTemplateSummary(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var q models.TemplateSummaryQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid query parameters", err))
		return
	}
	if err := h.v.ValidateStruct(&q); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	now := time.Now()
	if q.Year == 0 {
		q.Year = now.Year()
	}
	if q.Month == 0 {
		q.Month = int(now.Month())
	}

	summary, err := h.Service.GetTemplateSummary(ctx, userID, q.Year, q.Month, now)
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.JSON(http.StatusOK, summary)
}

func (h *TransactionHandler) GetCategoryGroups(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	records, err := h.Service.FetchAllCategoryGroups(ctx, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, records)
}

func (h *TransactionHandler) GetCategoriesWithGroups(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	records, err := h.Service.FetchAllCategoriesWithGroups(ctx, userID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, records)
}

func (h *TransactionHandler) GetCategoryGroupByID(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	record, err := h.Service.FetchCategoryGroupByID(ctx, userID, id)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, record)
}

func (h *TransactionHandler) InsertCategoryGroup(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	var record *models.CategoryGroupReq

	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	_, err := h.Service.InsertCategoryGroup(ctx, userID, record)
	if err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record created", "Success", http.StatusOK)
}

func (h *TransactionHandler) UpdateCategoryGroup(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	var record *models.CategoryGroupReq

	if err := c.ShouldBindJSON(&record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Invalid, "Invalid JSON", err))
		return
	}

	if err := h.v.ValidateStruct(record); err != nil {
		_ = c.Error(apperr.Wrap(apperr.Validation, err.Error(), err))
		return
	}

	_, err = h.Service.UpdateCategoryGroup(ctx, userID, id, record)
	if err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record updated", "Success", http.StatusOK)
}

func (h *TransactionHandler) DeleteCategoryGroup(c *gin.Context) {
	ctx := c.Request.Context()
	userID := c.GetInt64("user_id")

	id, err := utils.ParseID(c, "id")
	if err != nil {
		_ = c.Error(err)
		return
	}

	if err := h.Service.DeleteCategoryGroup(ctx, userID, id); err != nil {
		_ = c.Error(err)
		return
	}

	utils.SuccessMessage(c, "Record deleted", "Success", http.StatusOK)
}
