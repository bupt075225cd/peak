// Package syncer 行情定时同步。
//
// 行情每天只需在收盘后补齐一次：启动时若已过当日同步时刻则立即补一次，
// 之后每天同一时刻执行。无缺口时 EnsureQuotes 不会发起上游请求。
// 抓取失败只记 Warn（行情可降级为最近可用价），不阻塞服务。
package syncer

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	"peak/apps/asset-service/internal/service"
	"peak/libs/logger"
)

const (
	// DefaultSyncAt 默认同步时刻（东八区 21:00）：A 股/港股已收盘，场外基金净值大多已更新。
	DefaultSyncAt = 21 * time.Hour
	// syncZoneOffset 业务时区偏移，与账本「今天」的判定保持一致。
	syncZoneOffset = 8 * 3600
)

var syncZone = time.FixedZone("CST", syncZoneOffset)

// Syncer 行情增量同步器。
type Syncer struct {
	svc *service.Service
	log *logger.Logger
	at  time.Duration // 每日同步时刻，自 00:00 起的偏移
}

// New 创建同步器。at 为自 00:00 起的偏移，非正值回退到 21:00。
func New(svc *service.Service, log *logger.Logger, at time.Duration) *Syncer {
	if at <= 0 {
		at = DefaultSyncAt
	}
	return &Syncer{svc: svc, log: log, at: at}
}

// Start 启动后台同步：已过当日同步时刻则立即补一次，之后每天定时执行。
func (s *Syncer) Start(ctx context.Context) {
	go func() {
		now := time.Now().In(syncZone)
		if !scheduledAt(now, s.at).After(now) {
			s.runOnce(ctx)
		}
		for {
			now = time.Now().In(syncZone)
			next := nextRun(now, s.at)
			timer := time.NewTimer(next.Sub(now))
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
				s.runOnce(ctx)
			}
		}
	}()
}

// nextRun 返回严格晚于 now 的下一次执行时刻（东八区每日 at）。
func nextRun(now time.Time, at time.Duration) time.Time {
	next := scheduledAt(now, at)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

// scheduledAt 返回 now 当天的同步时刻。
func scheduledAt(now time.Time, at time.Duration) time.Time {
	year, month, day := now.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, now.Location()).Add(at)
}

// ParseSyncAt 解析 HH:MM 为自 00:00 起的偏移。
func ParseSyncAt(raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultSyncAt, nil
	}
	parsed, err := time.Parse("15:04", raw)
	if err != nil {
		return 0, fmt.Errorf("时间格式应为 HH:MM: %q", raw)
	}
	return time.Duration(parsed.Hour())*time.Hour + time.Duration(parsed.Minute())*time.Minute, nil
}

func (s *Syncer) runOnce(ctx context.Context) {
	symbols, err := s.svc.SyncQuotes(ctx)
	if err != nil {
		// 只记录数量与错误，不记录任何标的或持仓信息。
		s.log.Warn("market quotes sync failed", zap.Int("symbols", symbols), zap.String("error", err.Error()))
	} else if symbols > 0 {
		s.log.Info("market quotes synced", zap.Int("symbols", symbols))
	}
	// 汇率与行情同步回补；失败只告警，页面会在请求时按需刷新或明确报错。
	if err := s.svc.SyncFxRates(ctx); err != nil {
		s.log.Warn("market fx rates sync failed", zap.String("error", err.Error()))
	}
}
