package handler

import (
	"github.com/gin-gonic/gin"

	"peak/apps/asset-service/internal/service"
	"peak/libs/errors"
	httpx "peak/libs/http"
)

// registerCashflowRoutes 年度现金流（预算 + 月度追踪）路由。
func (h *Handler) registerCashflowRoutes(api *gin.RouterGroup) {
	api.GET("/cashflow", h.cashflowSummary)
	api.POST("/cashflow/items", h.createCashflowItem)
	// 排序走独立路径，避免与 /items/:id 的通配段冲突。
	api.PUT("/cashflow/order", h.reorderCashflowItems)
	api.PUT("/cashflow/items/:id", h.updateCashflowItem)
	api.DELETE("/cashflow/items/:id", h.deleteCashflowItem)
	// 收入/支出追踪：一次保存整月各项目的金额。
	api.PUT("/cashflow/months/:month/income", h.saveCashflowIncomeMonth)
	api.PUT("/cashflow/months/:month/expense", h.saveCashflowExpenseMonth)
	api.POST("/cashflow/items/:id/entries", h.createCashflowEntry)
	api.PUT("/cashflow/entries/:id", h.updateCashflowEntry)
	api.DELETE("/cashflow/entries/:id", h.deleteCashflowEntry)
}

func (h *Handler) cashflowSummary(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	summary, err := h.svc.CashflowSummary(c.Request.Context(), owner, c.Query("year"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, summary)
}

func (h *Handler) createCashflowItem(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in service.CashflowItemInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.CreateCashflowItem(c.Request.Context(), owner, traceID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) updateCashflowItem(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var in service.CashflowItemUpdate
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.UpdateCashflowItem(c.Request.Context(), owner, traceID(c), id, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) deleteCashflowItem(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteCashflowItem(c.Request.Context(), owner, traceID(c), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

type reorderCashflowRequest struct {
	IDs []uint64 `json:"ids"`
}

func (h *Handler) reorderCashflowItems(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in reorderCashflowRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	if err := h.svc.ReorderCashflowItems(c.Request.Context(), owner, traceID(c), in.IDs); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"reordered": true})
}

func (h *Handler) saveCashflowIncomeMonth(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in service.CashflowIncomeMonthInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	entries, err := h.svc.SaveCashflowIncomeMonth(c.Request.Context(), owner, traceID(c), c.Param("month"), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"entries": entries})
}

func (h *Handler) saveCashflowExpenseMonth(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in service.CashflowExpenseMonthInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	entries, err := h.svc.SaveCashflowExpenseMonth(c.Request.Context(), owner, traceID(c), c.Param("month"), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"entries": entries})
}

func (h *Handler) createCashflowEntry(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	itemID, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var in service.CashflowEntryInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	entry, err := h.svc.CreateCashflowEntry(c.Request.Context(), owner, traceID(c), itemID, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, entry)
}

func (h *Handler) updateCashflowEntry(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var in service.CashflowEntryInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	entry, err := h.svc.UpdateCashflowEntry(c.Request.Context(), owner, traceID(c), id, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, entry)
}

func (h *Handler) deleteCashflowEntry(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteCashflowEntry(c.Request.Context(), owner, traceID(c), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}
