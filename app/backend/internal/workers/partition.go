package workers

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

const PartitionLock int64 = 748291040

type Partition struct {
	pool *pgxpool.Pool
	log  *zap.Logger
}

func NewPartition(pool *pgxpool.Pool, log *zap.Logger) *Partition {
	return &Partition{pool: pool, log: log}
}

func (p *Partition) Run(ctx context.Context) {
	p.RunOnce(ctx)
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.RunOnce(ctx)
		}
	}
}

func (p *Partition) RunOnce(ctx context.Context) {
	conn, err := p.pool.Acquire(ctx)
	if err != nil {
		p.log.Warn("partition acquire failed", zap.String("error", err.Error()))
		return
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, PartitionLock).Scan(&locked); err != nil || !locked {
		return
	}
	defer func() { _, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, PartitionLock) }()

	var created int
	if err := conn.QueryRow(ctx, `SELECT ensure_monthly_partitions('audit_logs', NOW(), 2)`).Scan(&created); err != nil {
		p.log.Warn("partition audit ensure failed", zap.String("error", err.Error()))
	} else if created > 0 {
		p.log.Info("audit partitions created", zap.Int("count", created))
	}
	if err := conn.QueryRow(ctx, `SELECT ensure_monthly_partitions('proctoring_events', NOW(), 2)`).Scan(&created); err != nil {
		p.log.Warn("partition proctoring ensure failed", zap.String("error", err.Error()))
	} else if created > 0 {
		p.log.Info("proctoring partitions created", zap.Int("count", created))
	}
	var dropped int
	if err := conn.QueryRow(ctx, `SELECT drop_expired_partitions('proctoring_events')`).Scan(&dropped); err != nil {
		p.log.Warn("partition drop failed", zap.String("error", err.Error()))
	} else if dropped > 0 {
		p.log.Info("proctoring partitions dropped", zap.Int("count", dropped))
	}
}
