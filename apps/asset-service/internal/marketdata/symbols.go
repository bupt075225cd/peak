package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"peak/libs/domain"
)

// 全市场代码/名称检索来源。
//
// 与行情来源分开：名称属于低频、可缓存的证券主数据，检索结果会写回
// market_symbols 作为本地缓存，避免每次输入都直连第三方。
const (
	SymbolSourceMock      = "mock"
	SymbolSourceEastmoney = "eastmoney"

	defaultEastmoneyEndpoint = "https://searchapi.eastmoney.com/api/suggest/get"
	// 东方财富网页端公开 token（无账号、无密钥），仅用于联想检索。
	eastmoneyToken = "D43BF722C8E33BDC906FB84D85E326E8"
)

// SymbolInfo 一条证券主数据。
type SymbolInfo struct {
	Symbol   string
	Name     string
	Kind     string
	Market   string
	Currency string
}

// SymbolSource 按关键字检索全市场代码与名称。
type SymbolSource interface {
	Name() string
	Search(ctx context.Context, keyword string, limit int) ([]SymbolInfo, error)
}

// SymbolConfig 检索来源配置。
type SymbolConfig struct {
	// Provider 来源名：mock / eastmoney。
	Provider string
	// Endpoint 覆盖默认地址（内网代理或测试用）。
	Endpoint string
	// Timeout 单次请求超时，默认 3s。
	Timeout time.Duration
}

// NewSymbolSource 按配置创建检索来源。
func NewSymbolSource(cfg SymbolConfig) (SymbolSource, error) {
	switch cfg.Provider {
	case "", SymbolSourceMock:
		return NewMockSymbolSource(), nil
	case SymbolSourceEastmoney:
		endpoint := strings.TrimSpace(cfg.Endpoint)
		if endpoint == "" {
			endpoint = defaultEastmoneyEndpoint
		}
		timeout := cfg.Timeout
		if timeout <= 0 {
			timeout = 3 * time.Second
		}
		return &eastmoneySymbolSource{endpoint: endpoint, client: &http.Client{Timeout: timeout}}, nil
	default:
		return nil, fmt.Errorf("未知的资产名称来源: %q", cfg.Provider)
	}
}

// NewMockSymbolSource 返回离线实现：检索只依赖本地字典。
func NewMockSymbolSource() SymbolSource { return mockSymbolSource{} }

type mockSymbolSource struct{}

func (mockSymbolSource) Name() string { return SymbolSourceMock }

func (mockSymbolSource) Search(context.Context, string, int) ([]SymbolInfo, error) {
	return nil, nil
}

type eastmoneySymbolSource struct {
	endpoint string
	client   *http.Client
}

func (s *eastmoneySymbolSource) Name() string { return SymbolSourceEastmoney }

type eastmoneyPayload struct {
	QuotationCodeTable struct {
		Data []eastmoneyItem `json:"Data"`
	} `json:"QuotationCodeTable"`
}

type eastmoneyItem struct {
	Code     string `json:"Code"`
	Name     string `json:"Name"`
	Classify string `json:"Classify"`
	MktNum   string `json:"MktNum"`
}

func (s *eastmoneySymbolSource) Search(ctx context.Context, keyword string, limit int) ([]SymbolInfo, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 20 {
		limit = 20
	}
	query := url.Values{}
	query.Set("input", keyword)
	query.Set("type", "14")
	query.Set("token", eastmoneyToken)
	query.Set("count", strconv.Itoa(limit))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; peak-asset-service)")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("资产名称检索失败: HTTP %d", resp.StatusCode)
	}

	var payload eastmoneyPayload
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return nil, err
	}

	out := make([]SymbolInfo, 0, limit)
	seen := make(map[string]bool, limit)
	for _, item := range payload.QuotationCodeTable.Data {
		info, ok := mapEastmoneyItem(item)
		if !ok || seen[info.Symbol] {
			continue
		}
		seen[info.Symbol] = true
		out = append(out, info)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// symbolCodePattern 与资产库的代码校验保持一致，避免检索结果无法入库。
var symbolCodePattern = regexp.MustCompile(`^[0-9A-Za-z.\-]{2,16}$`)

// mapEastmoneyItem 把检索结果映射为资产类别/市场/币种；指数等不可持有标的直接丢弃。
func mapEastmoneyItem(item eastmoneyItem) (SymbolInfo, bool) {
	symbol := strings.ToUpper(strings.TrimSpace(item.Code))
	name := strings.TrimSpace(item.Name)
	if !symbolCodePattern.MatchString(symbol) || name == "" {
		return SymbolInfo{}, false
	}
	info := SymbolInfo{Symbol: symbol, Name: name, Currency: domain.LedgerCurrencyCNY}
	switch item.Classify {
	case "AStock", "BStock":
		info.Kind = domain.LedgerAssetStock
		info.Market = ashareMarket(item)
	case "Fund":
		info.Kind = domain.LedgerAssetETF
		info.Market = ashareMarket(item)
	case "OTCFUND":
		info.Kind = domain.LedgerAssetFundOTC
		info.Market = domain.LedgerMarketOTC
	case "Bond":
		info.Kind = domain.LedgerAssetBond
		info.Market = ashareMarket(item)
	case "HK":
		info.Kind = domain.LedgerAssetStock
		info.Market = domain.LedgerMarketHK
		info.Currency = domain.LedgerCurrencyHKD
	case "US":
		info.Kind = domain.LedgerAssetStock
		info.Market = domain.LedgerMarketUS
		info.Currency = domain.LedgerCurrencyUSD
	default:
		return SymbolInfo{}, false
	}
	return info, true
}

// ashareMarket 按东方财富市场编号映射沪深市场（MktNum: 1=沪，0=深）。
func ashareMarket(item eastmoneyItem) string {
	if item.MktNum == "1" {
		return domain.LedgerMarketSH
	}
	return domain.LedgerMarketSZ
}
