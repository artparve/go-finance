package budgetcache

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/artparve/go-finance/ledger/domain"
	"github.com/artparve/go-finance/ledger/internal/cachemetrics"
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

func (r *Redis) Get(ctx context.Context, revision int64) ([]domain.Budget, error) {
	data, err := r.client.Get(ctx, key(ctx)).Bytes()
	if errors.Is(err, redis.Nil) {
		cachemetrics.Budget.Add("misses", 1)
		return nil, nil
	}
	if err != nil {
		cachemetrics.Budget.Add("get_errors", 1)
		return nil, err
	}
	var cached cachedBudgets
	if err := json.Unmarshal(data, &cached); err != nil || cached.Revision != revision || cached.Budgets == nil {
		cachemetrics.Budget.Add("misses", 1)
		return nil, nil
	}
	cachemetrics.Budget.Add("hits", 1)
	return cached.Budgets, nil
}

func (r *Redis) Set(ctx context.Context, revision int64, budgets []domain.Budget) {
	data, err := json.Marshal(cachedBudgets{Revision: revision, Budgets: budgets})
	if err != nil {
		cachemetrics.Budget.Add("set_errors", 1)
		return
	}
	if err := r.client.Set(ctx, key(ctx), data, ttl).Err(); err != nil {
		cachemetrics.Budget.Add("set_errors", 1)
	}
}

func (r *Redis) Delete(ctx context.Context) {
	// The budget is already committed even if the request has since been canceled.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 300*time.Millisecond)
	defer cancel()
	if err := r.client.Del(ctx, key(ctx)).Err(); err != nil {
		cachemetrics.Budget.Add("delete_errors", 1)
		slog.Warn("budget cache invalidation failed", "err", err)
	}
}

func key(ctx context.Context) string {
	return "budgets:all:" + domain.Account(ctx)
}
