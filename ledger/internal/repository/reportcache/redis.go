package reportcache

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/artparve/go-finance/ledger/domain"
	"github.com/artparve/go-finance/ledger/internal/cachemetrics"
	"github.com/redis/go-redis/v9"
)

type Redis struct{ client *redis.Client }

func New(client *redis.Client) *Redis {
	return &Redis{client: client}
}

func (r *Redis) Get(ctx context.Context, key string) (map[string]domain.Money, error) {
	data, err := r.client.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		cachemetrics.Report.Add("misses", 1)
		return nil, nil
	}
	if err != nil {
		cachemetrics.Report.Add("get_errors", 1)
		return nil, err
	}
	var cached map[string]domain.Money
	if err := json.Unmarshal(data, &cached); err != nil || cached == nil {
		cachemetrics.Report.Add("misses", 1)
		return nil, nil
	}
	cachemetrics.Report.Add("hits", 1)
	return cached, nil
}

func (r *Redis) Set(ctx context.Context, key string, totals map[string]domain.Money) {
	value, err := json.Marshal(totals)
	if err != nil {
		cachemetrics.Report.Add("set_errors", 1)
		return
	}
	if err := r.client.Set(ctx, key, value, 30*time.Second).Err(); err != nil {
		cachemetrics.Report.Add("set_errors", 1)
	}
}
