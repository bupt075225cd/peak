package handler

import (
	"github.com/gin-gonic/gin"

	"peak/apps/asset-service/internal/service"
	"peak/libs/errors"
	httpx "peak/libs/http"
)

// registerIncomeRoutes 年度收支（家庭利润表）路由。
func (h *Handler) registerIncomeRoutes(api *gin.RouterGroup) {
	api.GET("/income", h.incomeSummary)
	api.POST("/income/entries", h.createIncomeEntry)
	api.PUT("/income/entries/:id", h.updateIncomeEntry)
	api.DELETE("/income/entries/:id", h.deleteIncomeEntry)
}

func (h *Handler) incomeSummary(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	summary, err := h.svc.IncomeSummary(c.Request.Context(), owner, c.Query("year"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, summary)
}

func (h *Handler) createIncomeEntry(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in service.IncomeEntryInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.CreateIncomeEntry(c.Request.Context(), owner, traceID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) updateIncomeEntry(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var in service.IncomeEntryUpdate
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.UpdateIncomeEntry(c.Request.Context(), owner, traceID(c), id, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) deleteIncomeEntry(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteIncomeEntry(c.Request.Context(), owner, traceID(c), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}
