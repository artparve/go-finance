package service

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/artparve/go-finance/ledger/domain"
	"golang.org/x/sync/errgroup"
)

func (l *Ledger) GetReportSummary(ctx context.Context, from, to string) (map[string]domain.Money, error) {
	period, err := domain.ParsePeriod(from, to)
	if err != nil {
		return nil, err
	}
	for {
		revision, err := l.repository.Revision(ctx)
		if err != nil {
			return nil, err
		}
		key := fmt.Sprintf("report:summary:%q:%d:%s:%s", domain.Account(ctx), revision, period.From, period.To)
		value, cacheErr := l.cache.Get(ctx, key)
		if value != nil {
			slog.Debug("report cache hit")
			return value, ctx.Err()
		}
		if cacheErr == nil {
			slog.Debug("report cache miss")
		}
		totals, err := l.calculateReport(ctx, period)
		if err != nil {
			return nil, err
		}
		current, err := l.repository.Revision(ctx)
		if err != nil {
			return nil, err
		}
		// If another request committed a write, calculate a coherent version.
		if current == revision {
			if cacheErr == nil {
				l.cache.Set(ctx, key, totals)
			}
			return totals, ctx.Err()
		}
	}
}

func (l *Ledger) calculateReport(ctx context.Context, period domain.Period) (map[string]domain.Money, error) {
	ctx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go reportHeartbeat(ctx, done)
	defer func() {
		stop()
		<-done
	}()

	categories, err := l.repository.Categories(ctx, period)
	if err != nil {
		return nil, err
	}
	totals := make(map[string]domain.Money, len(categories))
	var mu sync.Mutex
	workers, workerCtx := errgroup.WithContext(ctx)
	workers.SetLimit(8)
	for _, category := range categories {
		if workerCtx.Err() != nil {
			break
		}
		workers.Go(func() error {
			value, err := l.repository.CategoryTotal(workerCtx, period, category)
			if err != nil {
				return err
			}
			mu.Lock()
			totals[category] = value
			mu.Unlock()
			return nil
		})
	}
	if err := workers.Wait(); err != nil {
		return nil, err
	}
	return totals, ctx.Err()
}

func reportHeartbeat(ctx context.Context, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			slog.Info("report calculation in progress")
		}
	}
}
