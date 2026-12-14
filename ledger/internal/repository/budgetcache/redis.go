package budgetcache

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/artparve/go-finance/ledger/domain"
	"github.com/redis/go-redis/v9"
)

const ttl = 30 * time.Second

type Redis struct{ client *redis.Client }

type cachedBudgets struct {
	Revision int64           `json:"revision"`
	Budgets  []domain.Budget `json:"budgets"`
}

func New(client *redis.Client) *Redis {
	return &Redis{client: client}
}

func (r *Redis) Get(ctx context.Context, revision int64) ([]domain.Budget, bool) {
	data, err := r.client.Get(ctx, key(ctx)).Bytes()
	if err != nil {
		return nil, false
	}
	var cached cachedBudgets
	if err := json.Unmarshal(data, &cached); err != nil || cached.Revision != revision || cached.Budgets == nil {
		return nil, false
	}
	return cached.Budgets, true
}

func (r *Redis) Set(ctx context.Context, revision int64, budgets []domain.Budget) {
	if data, err := json.Marshal(cachedBudgets{Revision: revision, Budgets: budgets}); err == nil {
		_ = r.client.Set(ctx, key(ctx), data, ttl).Err()
	}
}

func (r *Redis) Delete(ctx context.Context) {
	// The budget is already committed even if the request has since been canceled.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 300*time.Millisecond)
	defer cancel()
	if err := r.client.Del(ctx, key(ctx)).Err(); err != nil {
		slog.Warn("budget cache invalidation failed", "err", err)
	}
}

func key(ctx context.Context) string {
	return "budgets:all:" + domain.Account(ctx)
}
