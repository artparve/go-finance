package reportcache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/artparve/go-finance/ledger/domain"
	"github.com/redis/go-redis/v9"
)

type Redis struct{ client *redis.Client }

func New(client *redis.Client) *Redis {
	return &Redis{client: client}
}

func (r *Redis) Get(ctx context.Context, key string) (map[string]domain.Money, bool) {
	data, err := r.client.Get(ctx, key).Bytes()
	if err != nil {
		return nil, false
	}
	var cached map[string]domain.Money
	if err := json.Unmarshal(data, &cached); err != nil || cached == nil {
		return nil, false
	}
	return cached, true
}

func (r *Redis) Set(ctx context.Context, key string, totals map[string]domain.Money) {
	if value, err := json.Marshal(totals); err == nil {
		_ = r.client.Set(ctx, key, value, 30*time.Second).Err()
	}
}
