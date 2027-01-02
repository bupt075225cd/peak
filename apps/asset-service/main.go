// asset-service 家庭资产账本服务：加密存储家庭资产与负债、月度快照、
// 资产组成聚合，并提供同意留痕、导出与密码学删除等隐私能力。
package main

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	gormlogger "gorm.io/gorm/logger"

	"peak/apps/asset-service/internal/handler"
	"peak/apps/asset-service/internal/marketdata"
	"peak/apps/asset-service/internal/repository"
	"peak/apps/asset-service/internal/service"
	"peak/apps/asset-service/internal/sweeper"
	"peak/apps/asset-service/internal/syncer"
	"peak/libs/config"
	"peak/libs/domain"
	httpx "peak/libs/http"
	"peak/libs/logger"
	"peak/libs/observability"
	"peak/libs/security"
)

func main() {
	cfgPath := os.Getenv("ASSET_CONFIG")
	if cfgPath == "" {
		cfgPath = "config.yaml"
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		panic(err)
	}

	dev := cfg.Bool("log.development", true)
	appLog := logger.New(dev)

	// 密钥 fail-fast：生产缺少密钥或仍使用内置开发密钥时拒绝启动，
	// 避免带着弱密钥上线（配置错误比"能跑起来"更重要）。
	keys, err := security.LoadKeys(security.KeyConfig{
		MasterKeys: masterKeys(cfg),
		IDKey:      cfg.String("security.ledger_id_key", ""),
		MACKey:     cfg.String("security.ledger_mac_key", ""),
		Version:    cfg.Int("security.key_version", 1),
		AllowDev:   cfg.Bool("security.allow_dev_keys", true),
	})
	if err != nil {
		appLog.Error("ledger keys invalid", zap.String("error", err.Error()))
		panic(err)
	}
	if keys.IsDev() {
		appLog.Warn("ledger encryption is using built-in development keys; set LEDGER_MASTER_KEY/LEDGER_ID_KEY/LEDGER_MAC_KEY and LEDGER_ALLOW_DEV_KEYS=false in production")
	}

	shutdown, err := observability.InitTracer(context.Background(), "asset-service", cfg.String("tracing.endpoint", ""))
	if err != nil {
		appLog.Error("init tracer failed", zap.String("error", err.Error()))
	}
	defer func() { _ = shutdown(context.Background()) }()

	db, err := domain.OpenDBFromConfig(cfg, gormLogLevel(dev))
	if err != nil {
		panic(err)
	}
	if err := domain.Migrate(db); err != nil {
		panic(err)
	}
	if sqlDB, derr := db.DB(); derr == nil {
		observability.RegisterDBStats(sqlDB, "asset-service")
	}

	// 休市日历：内置 A 股休市日；marketdata.holidays 可追加逗号/空白分隔的 YYYY-MM-DD。
	if err := marketdata.SetHolidays(strings.FieldsFunc(cfg.String("marketdata.holidays", ""), func(r rune) bool {
		return r == ',' || r == '，' || r == ' ' || r == '\n' || r == '\t'
	})); err != nil {
		appLog.Error("invalid marketdata.holidays, trading calendar ignores holidays", zap.String("error", err.Error()))
	}

	// 行情每日同步时刻与「当日行情就绪」时刻保持一致：收盘前不抓取今天。
	quoteReadyAt, aerr := syncer.ParseSyncAt(cfg.String("marketdata.sync_at", "21:00"))
	if aerr != nil {
		appLog.Warn("invalid marketdata.sync_at, fallback to 21:00", zap.String("error", aerr.Error()))
		quoteReadyAt = syncer.DefaultSyncAt
	}

	repo := repository.New(db)
	svc := service.New(repo, keys, service.Options{
		ReauthWindow:      durationOr(cfg.String("security.reauth_window", "5m"), 5*time.Minute),
		MaxItems:          cfg.Int("security.max_items", 2000),
		MaxReturnRecords:  cfg.Int("security.max_return_records", 5000),
		DeletionGraceDays: cfg.Int("security.deletion_grace_days", domain.LedgerDeletionGraceDays),
		QuoteReadyAt:      quoteReadyAt,
	})
	svc.SetLogger(appLog.Logger)

	// 年维度上线迁移：历史预算项归入当前年度并重算行 MAC，必须在开始服务前完成。
	currentYear := time.Now().Format("2006")
	if n, err := svc.BackfillCashflowItemYears(context.Background(), currentYear); err != nil {
		appLog.Error("backfill cashflow item years failed", zap.String("error", err.Error()))
		panic(err)
	} else if n > 0 {
		appLog.Info("backfilled cashflow item years", zap.Int("rows", n), zap.String("year", currentYear))
	}

	// 行情来源：默认使用真实行情；配置错误直接拒绝启动，避免静默回退到 mock。
	quoteProvider, qerr := marketdata.New(marketdata.Config{
		Provider:     cfg.String("marketdata.provider", marketdata.QuoteProviderTencent),
		Endpoint:     cfg.String("marketdata.kline_endpoint", ""),
		FundEndpoint: cfg.String("marketdata.fund_endpoint", ""),
		Timeout:      durationOr(cfg.String("marketdata.timeout", "5s"), 5*time.Second),
	})
	if qerr != nil {
		appLog.Error("market data provider invalid", zap.String("error", qerr.Error()))
		panic(qerr)
	}
	svc.SetQuoteProvider(quoteProvider)
	// 汇率来源与行情来源共用同一配置（tencent / mock），默认腾讯公开行情接口。
	fxProvider, fxerr := marketdata.NewFxProvider(marketdata.Config{
		Provider:     cfg.String("marketdata.provider", marketdata.QuoteProviderTencent),
		Endpoint:     cfg.String("marketdata.kline_endpoint", ""),
		FundEndpoint: cfg.String("marketdata.fund_endpoint", ""),
		Timeout:      durationOr(cfg.String("marketdata.timeout", "5s"), 5*time.Second),
	})
	if fxerr != nil {
		appLog.Error("fx rate provider invalid", zap.String("error", fxerr.Error()))
		panic(fxerr)
	}
	svc.SetFxProvider(fxProvider)

	// 资产名称检索来源：补齐本地字典之外的全市场代码，失败时回退本地字典。
	symbolSource, serr := marketdata.NewSymbolSource(marketdata.SymbolConfig{
		Provider: cfg.String("marketdata.symbol_source", "mock"),
		Endpoint: cfg.String("marketdata.symbol_endpoint", ""),
	})
	if serr != nil {
		appLog.Warn("symbol source unavailable, fallback to local dictionary", zap.String("error", serr.Error()))
		observability.LedgerSymbolSourceFallbackTotal.WithLabelValues("config").Inc()
		symbolSource = marketdata.NewMockSymbolSource()
	}
	svc.SetSymbolSource(symbolSource)

	sweeper.New(svc, appLog, durationOr(cfg.String("security.sweeper_interval", "1h"), time.Hour)).
		Start(context.Background())
	syncer.New(svc, appLog, quoteReadyAt).
		Start(context.Background())

	h := handler.New(svc)

	server := httpx.NewServer(appLog, dev)
	engine := server.Engine()
	engine.Use(observability.MetricsMiddleware())
	engine.Use(observability.TracingMiddleware())
	observability.RegisterMetricsEndpoint(engine)
	engine.GET("/healthz", func(c *gin.Context) {
		httpx.OK(c, gin.H{"status": "ok"})
	})
	h.RegisterRoutes(engine)

	addr := ":" + cfg.String("server.port", "8085")
	if err := server.Run(addr); err != nil {
		appLog.Error("server exit", zap.String("error", err.Error()))
	}
}

// masterKeys 读取主密钥版本表。
//
// 支持 security.ledger_master_key（当前版本）与
// security.ledger_master_key_previous（上一版本，仅解密），便于轮换。
func masterKeys(cfg *config.Loader) map[int]string {
	version := cfg.Int("security.key_version", 1)
	if version <= 0 {
		version = 1
	}
	out := map[int]string{}
	if cur := cfg.String("security.ledger_master_key", ""); cur != "" {
		out[version] = cur
	}
	if prev := cfg.String("security.ledger_master_key_previous", ""); prev != "" && version > 1 {
		out[version-1] = prev
	}
	return out
}

func durationOr(raw string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(raw); err == nil && d > 0 {
		return d
	}
	return def
}

func gormLogLevel(dev bool) gormlogger.LogLevel {
	if dev {
		return gormlogger.Info
	}
	return gormlogger.Warn
}
