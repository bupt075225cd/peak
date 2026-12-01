// Package syncer 行情定时同步。
//
// 与 sweeper 同构：启动即补一次缺口，之后按间隔增量抓取。
// 抓取失败只记 Warn（行情可降级为最近可用价），不阻塞服务。
package syncer

import (
	"context"
	"time"

	"go.uber.org/zap"

	"peak/apps/asset-service/internal/service"
	"peak/libs/logger"
)

// Syncer 行情增量同步器。
type Syncer struct {
	svc      *service.Service
	log      *logger.Logger
	interval time.Duration
}

// New 创建同步器。
func New(svc *service.Service, log *logger.Logger, interval time.Duration) *Syncer {
	if interval <= 0 {
		interval = 30 * time.Minute
	}
	return &Syncer{svc: svc, log: log, interval: interval}
}

// Start 启动后台同步（启动即抓一次，随后按间隔执行）。
func (s *Syncer) Start(ctx context.Context) {
	go func() {
		s.runOnce(ctx)
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.runOnce(ctx)
			}
		}
	}()
}

func (s *Syncer) runOnce(ctx context.Context) {
	symbols, err := s.svc.SyncQuotes(ctx)
	if err != nil {
		// 只记录数量与错误，不记录任何标的或持仓信息。
		s.log.Warn("market quotes sync failed", zap.Int("symbols", symbols), zap.String("error", err.Error()))
		return
	}
	if symbols > 0 {
		s.log.Info("market quotes synced", zap.Int("symbols", symbols))
	}
}
