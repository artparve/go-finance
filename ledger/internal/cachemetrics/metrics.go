package cachemetrics

import (
	"expvar"
	"fmt"
	"net/http"
)

var (
	counters = new(expvar.Map).Init()
	Report   = newCache("report")
	Budget   = newCache("budget")
)

func newCache(name string) *expvar.Map {
	cache := new(expvar.Map).Init()
	for _, metric := range []string{"hits", "misses", "get_errors", "set_errors"} {
		cache.Set(metric, new(expvar.Int))
	}
	if name == "budget" {
		cache.Set("delete_errors", new(expvar.Int))
	}
	counters.Set(name, cache)
	return cache
}

func ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintln(w, counters)
}
