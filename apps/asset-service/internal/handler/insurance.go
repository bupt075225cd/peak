package handler

import (
	"github.com/gin-gonic/gin"

	"peak/apps/asset-service/internal/service"
	"peak/libs/errors"
	httpx "peak/libs/http"
)

// registerInsuranceRoutes 注册家庭保险保单路由。
func (h *Handler) registerInsuranceRoutes(api *gin.RouterGroup) {
	api.GET("/insurance/policies", h.listInsurancePolicies)
	api.POST("/insurance/policies", h.createInsurancePolicy)
	api.PUT("/insurance/policies/:id", h.updateInsurancePolicy)
	api.DELETE("/insurance/policies/:id", h.deleteInsurancePolicy)
}

func (h *Handler) listInsurancePolicies(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	items, err := h.svc.ListInsurancePolicies(c.Request.Context(), owner)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"items": items})
}

func (h *Handler) createInsurancePolicy(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in service.InsurancePolicyInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.CreateInsurancePolicy(c.Request.Context(), owner, traceID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) updateInsurancePolicy(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var in service.InsurancePolicyUpdateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.UpdateInsurancePolicy(c.Request.Context(), owner, traceID(c), id, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) deleteInsurancePolicy(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteInsurancePolicy(c.Request.Context(), owner, traceID(c), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}
