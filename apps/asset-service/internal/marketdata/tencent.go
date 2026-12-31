package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// 腾讯行情来源：公开 K 线接口（无需密钥）。
//
// 覆盖沪深/北交所股票、场内基金（ETF/LOF）、债券，以及港股、美股；
// 场外基金没有 K 线，回退到东方财富公开的基金净值接口。
// 价格均为不复权收盘价/单位净值，与用户录入的成交价口径一致。
const (
	QuoteProviderTencent = "tencent"
	QuoteProviderMock    = "mock"

	defaultTencentKlineEndpoint  = "https://web.ifzq.gtimg.cn/appstock/app/kline/kline"
	defaultEastmoneyFundEndpoint = "https://api.fund.eastmoney.com/f10/lsjz"
	// 东方财富基金净值接口要求来源页为天天基金，否则返回空数据。
	eastmoneyFundReferer = "https://fundf10.eastmoney.com/"
	// 基金净值接口单页最多 20 条，需要按页回溯历史区间。
	fundPageSize = 20
	fundMaxPages = 40
	// 货币型基金：单位净值固定 1.0000，DWJZ 返回的是每万份收益而非净值。
	fundTypeMoney            = "005"
	moneyFundUnitPriceScaled = 10_000
)

// TencentProvider 通过腾讯 K 线获取交易所标的行情，场外基金回退东财净值。
type TencentProvider struct {
	klineEndpoint string
	fundEndpoint  string
	client        *http.Client
}

// NewTencent 创建腾讯行情来源。
func NewTencent(cfg Config) *TencentProvider {
	klineEndpoint := strings.TrimSpace(cfg.Endpoint)
	if klineEndpoint == "" {
		klineEndpoint = defaultTencentKlineEndpoint
	}
	fundEndpoint := strings.TrimSpace(cfg.FundEndpoint)
	if fundEndpoint == "" {
		fundEndpoint = defaultEastmoneyFundEndpoint
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &TencentProvider{
		klineEndpoint: klineEndpoint,
		fundEndpoint:  fundEndpoint,
		client:        &http.Client{Timeout: timeout},
	}
}

// Name 返回来源名。
func (p *TencentProvider) Name() string { return QuoteProviderTencent }

// FetchDaily 抓取 [from, to] 区间内各标的的收盘价/净值。
//
// 单个标的失败不阻断其他标的；全部失败时返回首个错误，由调用方降级为
// 最近可用价。非交易日由上游自然缺行，调用方按前值填充。
func (p *TencentProvider) FetchDaily(ctx context.Context, symbols []string, from, to time.Time) ([]Quote, error) {
	from = dateOnly(from)
	to = dateOnly(to)
	if to.Before(from) {
		return nil, nil
	}
	out := make([]Quote, 0, len(symbols))
	var firstErr error
	for _, raw := range symbols {
		symbol := strings.ToUpper(strings.TrimSpace(raw))
		if symbol == "" {
			continue
		}
		quotes, err := p.fetchSymbol(ctx, symbol, from, to)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		out = append(out, quotes...)
	}
	return out, firstErr
}

func (p *TencentProvider) fetchSymbol(ctx context.Context, symbol string, from, to time.Time) ([]Quote, error) {
	code, ok := tencentSymbolCode(symbol)
	if ok {
		quotes, err := p.fetchKline(ctx, symbol, code, from, to)
		if err != nil || len(quotes) > 0 {
			return quotes, err
		}
		// 债券等跨市场品种可能只在正确的前缀下上市，首个前缀无数据时反向再试一次。
		if alt, ok := alternateTencentCode(symbol, code); ok {
			quotes, err = p.fetchKline(ctx, symbol, alt, from, to)
			if err != nil || len(quotes) > 0 {
				return quotes, err
			}
		}
	}
	// 场外基金没有 K 线，改用基金单位净值；失败仍按错误上报。
	if !isSixDigits(symbol) {
		return nil, nil
	}
	return p.fetchFundNAV(ctx, symbol, from, to)
}

type tencentKlinePayload struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data map[string]struct {
		Day [][]string `json:"day"`
	} `json:"data"`
}

func (p *TencentProvider) fetchKline(ctx context.Context, symbol, code string, from, to time.Time) ([]Quote, error) {
	fromStr, toStr := from.Format(DateLayout), to.Format(DateLayout)
	count := int(to.Sub(from).Hours()/24) + 10
	if count > 800 {
		count = 800
	}
	query := url.Values{}
	query.Set("param", fmt.Sprintf("%s,day,%s,%s,%d", code, fromStr, toStr, count))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.klineEndpoint+"?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; peak-asset-service)")
	req.Header.Set("Referer", "https://gu.qq.com/")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("行情抓取失败: HTTP %d", resp.StatusCode)
	}

	var payload tencentKlinePayload
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		return nil, err
	}
	if payload.Code != 0 {
		return nil, fmt.Errorf("行情抓取失败: %s", strings.TrimSpace(payload.Msg))
	}
	rows := payload.Data[code].Day
	out := make([]Quote, 0, len(rows))
	for _, row := range rows {
		if len(row) < 3 {
			continue
		}
		date, price := row[0], row[2]
		if date < fromStr || date > toStr {
			continue
		}
		scaled, ok := parsePriceScaled(price)
		if !ok {
			continue
		}
		out = append(out, Quote{Symbol: symbol, TradeDate: date, PriceScaled: scaled, Source: p.Name()})
	}
	return out, nil
}

type eastmoneyFundPayload struct {
	Data *struct {
		LSJZList []struct {
			Date string `json:"FSRQ"`
			NAV  string `json:"DWJZ"`
		} `json:"LSJZList"`
		FundType string `json:"FundType"`
		SYType   string `json:"SYType"`
	} `json:"Data"`
	TotalCount int `json:"TotalCount"`
}

// fetchFundNAV 按页拉取场外基金单位净值：接口单页最多 20 条，按总条数回溯。
func (p *TencentProvider) fetchFundNAV(ctx context.Context, symbol string, from, to time.Time) ([]Quote, error) {
	fromStr, toStr := from.Format(DateLayout), to.Format(DateLayout)
	out := make([]Quote, 0, 32)
	moneyFund := false
	for page := 1; page <= fundMaxPages; page++ {
		query := url.Values{}
		query.Set("fundCode", symbol)
		query.Set("pageIndex", strconv.Itoa(page))
		query.Set("pageSize", strconv.Itoa(fundPageSize))
		query.Set("startDate", fromStr)
		query.Set("endDate", toStr)

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.fundEndpoint+"?"+query.Encode(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; peak-asset-service)")
		req.Header.Set("Referer", eastmoneyFundReferer)
		resp, err := p.client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			return nil, fmt.Errorf("基金净值抓取失败: HTTP %d", resp.StatusCode)
		}
		var payload eastmoneyFundPayload
		decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload)
		_ = resp.Body.Close()
		if decodeErr != nil {
			return nil, decodeErr
		}
		if payload.Data == nil || len(payload.Data.LSJZList) == 0 {
			break
		}
		// 货币型基金 DWJZ 是每万份收益（如 0.3584），不是单位净值；按固定 1.0000 估值。
		// 部分分页响应可能不带 FundType/SYType，命中一次后整只基金沿用该口径。
		if payload.Data.FundType == fundTypeMoney || strings.Contains(payload.Data.SYType, "每万份收益") {
			moneyFund = true
		}
		oldest := ""
		for _, item := range payload.Data.LSJZList {
			if item.Date == "" {
				continue
			}
			oldest = item.Date
			if item.Date < fromStr || item.Date > toStr {
				continue
			}
			scaled := int64(moneyFundUnitPriceScaled)
			if !moneyFund {
				var ok bool
				scaled, ok = parsePriceScaled(item.NAV)
				if !ok {
					continue
				}
			}
			out = append(out, Quote{
				Symbol: symbol, TradeDate: item.Date, PriceScaled: scaled, Source: "eastmoney-fund",
			})
		}
		// 已追溯到区间起点，或已取完总条数，停止翻页。
		if oldest <= fromStr {
			break
		}
		if payload.TotalCount > 0 && page*fundPageSize >= payload.TotalCount {
			break
		}
	}
	return out, nil
}

// tencentSymbolCode 把资产代码映射为腾讯行情代码（沪/深/北/港/美）。
func tencentSymbolCode(symbol string) (string, bool) {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if symbol == "" {
		return "", false
	}
	if isSixDigits(symbol) {
		switch symbol[0] {
		case '5', '6', '9':
			return "sh" + symbol, true
		case '4', '8':
			return "bj" + symbol, true
		default:
			return "sz" + symbol, true
		}
	}
	if len(symbol) == 5 && isDigits(symbol) {
		return "hk" + symbol, true
	}
	// 美股代码可能包含点号（如 BRK.B），腾讯统一以小写 us 前缀访问。
	if isUSSymbol(symbol) {
		return "us" + symbol, true
	}
	return "", false
}

// alternateTencentCode 返回另一个交易所前缀的候选代码。
//
// 债券代码（沪市 01x/10x/11x/12x/13x，深市 12x/11x）在腾讯行情里只认
// 上市交易所的前缀，例如 019547 只有 sh019547 有数据。仅对 01x/1xx 且
// 初始前缀为 sz 的代码反向重试，避免把 000xxx 股票误映射到沪市指数。
func alternateTencentCode(symbol, primary string) (string, bool) {
	if !strings.HasPrefix(primary, "sz") {
		return "", false
	}
	if !strings.HasPrefix(symbol, "01") && !strings.HasPrefix(symbol, "1") {
		return "", false
	}
	return "sh" + symbol, true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isSixDigits(s string) bool { return len(s) == 6 && isDigits(s) }

func isUSSymbol(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 'A' || c > 'Z') && c != '.' {
			return false
		}
	}
	return true
}

// parsePriceScaled 把十进制价格字符串转换为 1e-4 元定点整数（四舍五入）。
// 纯整数运算，避免浮点误差；非正数、非法格式返回 false。
func parsePriceScaled(raw string) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "-") {
		return 0, false
	}
	intPart, fracPart := raw, ""
	if i := strings.IndexByte(raw, '.'); i >= 0 {
		intPart, fracPart = raw[:i], raw[i+1:]
	}
	if intPart == "" {
		intPart = "0"
	}
	if !isDigits(intPart) || (fracPart != "" && !isDigits(fracPart)) {
		return 0, false
	}
	roundUp := false
	if len(fracPart) > 4 {
		roundUp = fracPart[4] >= '5'
		fracPart = fracPart[:4]
	}
	for len(fracPart) < 4 {
		fracPart += "0"
	}
	intValue, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil || intValue > (1<<62)/10000 {
		return 0, false
	}
	fracValue, err := strconv.ParseInt(fracPart, 10, 64)
	if err != nil {
		return 0, false
	}
	scaled := intValue*10000 + fracValue
	if roundUp {
		scaled++
	}
	if scaled <= 0 {
		return 0, false
	}
	return scaled, true
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}
