package ledger

import (
	"context"
	"expvar"
	"io"
	"maps"
	"net"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/artparve/go-finance/ledger/domain"
	"github.com/artparve/go-finance/ledger/internal/cachemetrics"
	"github.com/artparve/go-finance/ledger/internal/repository/budgetcache"
	"github.com/artparve/go-finance/ledger/internal/repository/reportcache"
	"github.com/artparve/go-finance/ledger/internal/service"
	"github.com/redis/go-redis/v9"
)

func TestReportWithRedisFailure(t *testing.T) {
	want := map[string]Money{"food": 1250, "books": 750}
	for _, tc := range []struct {
		name string
		dial func(context.Context, string, string) (net.Conn, error)
	}{
		{name: "unavailable", dial: refuseRedisConnection},
		{name: "unresponsive", dial: acceptWithoutReply},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var attempts atomic.Int32
			options := redisOptions("unused:6379", "", 0)
			options.Dialer = func(ctx context.Context, network, addr string) (net.Conn, error) {
				attempts.Add(1)
				return tc.dial(ctx, network, addr)
			}
			client := redis.NewClient(options)
			defer client.Close()

			ledger := service.New(reportRepository{totals: want}, reportcache.New(client), budgetcache.New(client))
			ctx, cancel := context.WithTimeout(WithAccount(context.Background(), "owner"), 2*time.Second)
			defer cancel()
			errorsBefore := metricValue(cachemetrics.Report, "get_errors")
			missesBefore := metricValue(cachemetrics.Report, "misses")

			start := time.Now()
			got, err := ledger.GetReportSummary(ctx, "2026-01-01", "2026-01-31")
			elapsed := time.Since(start)
			t.Logf("report returned in %s", elapsed)
			if err != nil || !maps.Equal(got, want) {
				t.Fatalf("want report %v, got %v: %v", want, got, err)
			}
			if elapsed > 750*time.Millisecond {
				t.Fatalf("report took %s, want at most 750ms", elapsed)
			}
			if got := attempts.Load(); got != 1 {
				t.Errorf("want one Redis connection attempt on a failed lookup, got %d", got)
			}
			checkMetricDelta(t, cachemetrics.Report, "get_errors", errorsBefore, 1)
			checkMetricDelta(t, cachemetrics.Report, "misses", missesBefore, 0)
		})
	}
}

func TestRedisCacheErrorCounters(t *testing.T) {
	options := redisOptions("unused:6379", "", 0)
	options.Dialer = refuseRedisConnection
	client := redis.NewClient(options)
	defer client.Close()
	report := reportcache.New(client)
	budget := budgetcache.New(client)
	ctx := WithAccount(context.Background(), "owner")

	for _, tc := range []struct {
		counters *expvar.Map
		metric   string
		run      func()
	}{
		{cachemetrics.Report, "set_errors", func() { report.Set(ctx, "report", map[string]Money{"food": 100}) }},
		{cachemetrics.Budget, "get_errors", func() { _, _ = budget.Get(ctx, 1) }},
		{cachemetrics.Budget, "set_errors", func() { budget.Set(ctx, 1, []Budget{{Category: "food", Limit: 100}}) }},
		{cachemetrics.Budget, "delete_errors", func() { budget.Delete(ctx) }},
	} {
		before := metricValue(tc.counters, tc.metric)
		tc.run()
		checkMetricDelta(t, tc.counters, tc.metric, before, 1)
	}
}

func refuseRedisConnection(context.Context, string, string) (net.Conn, error) {
	return nil, syscall.ECONNREFUSED
}

func acceptWithoutReply(context.Context, string, string) (net.Conn, error) {
	client, server := net.Pipe()
	go func() {
		defer server.Close()
		// Read Redis requests and leave the connection open without sending a response.
		_, _ = io.Copy(io.Discard, server)
	}()
	return client, nil
}

func checkMetricDelta(t *testing.T, counters *expvar.Map, name string, before, want int64) {
	t.Helper()
	if got := metricValue(counters, name) - before; got != want {
		t.Errorf("%s increment = %d, want %d", name, got, want)
	}
}

func metricValue(counters *expvar.Map, name string) int64 {
	return counters.Get(name).(*expvar.Int).Value()
}

type reportRepository struct {
	domain.Repository
	totals map[string]Money
}

func (r reportRepository) Revision(context.Context) (int64, error) {
	return 1, nil
}

func (r reportRepository) Categories(context.Context, domain.Period) ([]string, error) {
	return []string{"food", "books"}, nil
}

func (r reportRepository) CategoryTotal(_ context.Context, _ domain.Period, category string) (Money, error) {
	return r.totals[category], nil
}
