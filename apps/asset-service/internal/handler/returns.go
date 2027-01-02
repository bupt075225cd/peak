package handler

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"peak/apps/asset-service/internal/service"
	"peak/libs/errors"
	httpx "peak/libs/http"
)

// registerReturnsRoutes 注册收益页与自动化资产核算相关路由。
//
// 路径统一挂在 /api/ledger 下：网关按前缀转发并执行用户级限流；
// 行情抓取全部在服务端完成，浏览器不直连第三方接口。
func (h *Handler) registerReturnsRoutes(api *gin.RouterGroup) {
	// 收益聚合（含持仓、覆盖率、校准点）
	api.GET("/returns", h.returns)
	api.GET("/market-symbols", h.searchSymbols)
	api.GET("/marketdata/status", h.marketStatus)
	api.POST("/marketdata/refresh", h.refreshQuotes)

	// 资产库
	api.GET("/portfolio/assets", h.listAssets)
	api.POST("/portfolio/assets", h.createAsset)
	api.PATCH("/portfolio/assets/:id", h.updateAsset)

	// 交易流水
	api.GET("/portfolio/trades", h.listTrades)
	api.POST("/portfolio/trades", h.createTrade)
	api.POST("/portfolio/trades/:id/confirm", h.confirmTradeNAV)
	api.PATCH("/portfolio/trades/:id", h.updateTrade)
	api.DELETE("/portfolio/trades/:id", h.deleteTrade)

	// 期初现金与外部资金流水
	api.GET("/portfolio/cash", h.getCashAccount)
	api.PUT("/portfolio/cash", h.setCashAccount)
	api.GET("/portfolio/cash-flows", h.listCashFlows)
	api.POST("/portfolio/cash-flows", h.createCashFlow)
	api.DELETE("/portfolio/cash-flows/:id", h.deleteCashFlow)

	// 现金调整（分红/票息/费用/税）
	api.GET("/portfolio/cash-adjustments", h.listCashAdjustments)
	api.POST("/portfolio/cash-adjustments", h.createCashAdjustment)
	api.DELETE("/portfolio/cash-adjustments/:id", h.deleteCashAdjustment)
	// 红利再投资（一次录入同时生成现金分红与买入交易）
	api.POST("/portfolio/dividend-reinvestments", h.createDividendReinvestment)

	// 份额调整（基金份额合并/拆分）
	api.GET("/portfolio/share-adjustments", h.listShareAdjustments)
	api.POST("/portfolio/share-adjustments", h.createShareAdjustment)
	api.DELETE("/portfolio/share-adjustments/:id", h.deleteShareAdjustment)

	// 手工校准（行情缺失/特殊资产的兜底）
	api.GET("/portfolio/adjustments", h.listValuations)
	api.POST("/portfolio/adjustments", h.upsertValuation)
	api.DELETE("/portfolio/adjustments/:id", h.deleteValuation)
}

// ── 收益聚合与行情 ────────────────────────────────────────

func (h *Handler) returns(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	memberID, err := parseMemberFilter(c.Query("member_id"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	view, err := h.svc.ReturnsRangeForMember(c.Request.Context(), owner, c.Query("from"), c.Query("to"), memberID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

// parseMemberFilter 解析收益页的成员筛选：空值表示全部，0 表示未归属成员。
func parseMemberFilter(raw string) (*uint64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return nil, errors.New(errors.CodeInvalidArgument, "member_id 参数无效")
	}
	return &id, nil
}

func (h *Handler) searchSymbols(c *gin.Context) {
	items, err := h.svc.SearchSymbols(c.Request.Context(), c.Query("q"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"items": items})
}

func (h *Handler) marketStatus(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	status, err := h.svc.MarketStatus(c.Request.Context(), owner)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, status)
}

func (h *Handler) refreshQuotes(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	count, err := h.svc.RefreshQuotes(c.Request.Context(), owner)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	status, err := h.svc.MarketStatus(c.Request.Context(), owner)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"refreshed": count, "status": status})
}

// ── 资产库 ────────────────────────────────────────────────

func (h *Handler) listAssets(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	items, err := h.svc.ListAssets(c.Request.Context(), owner)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"items": items})
}

func (h *Handler) createAsset(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in service.AssetInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.CreateAsset(c.Request.Context(), owner, traceID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) updateAsset(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var in service.AssetPatchInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.UpdateAsset(c.Request.Context(), owner, traceID(c), id, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

// ── 交易 ──────────────────────────────────────────────────

func (h *Handler) listTrades(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	items, err := h.svc.ListTrades(c.Request.Context(), owner)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"items": items})
}

func (h *Handler) createTrade(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in service.TradeInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.CreateTrade(c.Request.Context(), owner, traceID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) confirmTradeNAV(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var in struct {
		PriceScaled int64 `json:"price_scaled"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.ConfirmTradeNAV(c.Request.Context(), owner, traceID(c), id, in.PriceScaled)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) updateTrade(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var in service.TradeUpdateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.UpdateTrade(c.Request.Context(), owner, traceID(c), id, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) deleteTrade(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteTrade(c.Request.Context(), owner, traceID(c), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

// ── 现金 ──────────────────────────────────────────────────

func (h *Handler) getCashAccount(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	view, err := h.svc.GetCashAccount(c.Request.Context(), owner)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) setCashAccount(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in service.CashAccountView
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.SetCashAccount(c.Request.Context(), owner, traceID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) listCashFlows(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	items, err := h.svc.ListCashFlows(c.Request.Context(), owner)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"items": items})
}

func (h *Handler) createCashFlow(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in service.CashFlowInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.CreateCashFlow(c.Request.Context(), owner, traceID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) deleteCashFlow(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteCashFlow(c.Request.Context(), owner, traceID(c), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

// ── 现金调整 ──────────────────────────────────────────────

func (h *Handler) listCashAdjustments(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	items, err := h.svc.ListCashAdjustments(c.Request.Context(), owner)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"items": items})
}

func (h *Handler) createCashAdjustment(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in service.CashAdjustmentInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.CreateCashAdjustment(c.Request.Context(), owner, traceID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) deleteCashAdjustment(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteCashAdjustment(c.Request.Context(), owner, traceID(c), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

func (h *Handler) createDividendReinvestment(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in service.DividendReinvestmentInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.CreateDividendReinvestment(c.Request.Context(), owner, traceID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

// ── 份额调整 ──────────────────────────────────────────────

func (h *Handler) listShareAdjustments(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	items, err := h.svc.ListShareAdjustments(c.Request.Context(), owner)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"items": items})
}

func (h *Handler) createShareAdjustment(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in service.ShareAdjustmentInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.CreateShareAdjustment(c.Request.Context(), owner, traceID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) deleteShareAdjustment(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteShareAdjustment(c.Request.Context(), owner, traceID(c), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

// ── 手工校准 ──────────────────────────────────────────────

func (h *Handler) listValuations(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	items, err := h.svc.ListValuations(c.Request.Context(), owner)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"items": items})
}

func (h *Handler) upsertValuation(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	var in service.ValuationInput
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, errors.New(errors.CodeInvalidArgument, "请求参数格式错误"))
		return
	}
	view, err := h.svc.UpsertValuation(c.Request.Context(), owner, traceID(c), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, view)
}

func (h *Handler) deleteValuation(c *gin.Context) {
	owner, ok := h.owner(c)
	if !ok {
		return
	}
	id, err := parseID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteValuation(c.Request.Context(), owner, traceID(c), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}
