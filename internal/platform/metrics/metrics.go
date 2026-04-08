package metrics

import (
	"encoding/json"
	"net/http"
	"sync"
)

type Registry struct {
	mu       sync.RWMutex
	counters map[string]int64
}

func NewRegistry() *Registry {
	return &Registry{
		counters: make(map[string]int64),
	}
}

func (r *Registry) Inc(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.counters[name]++
}

func (r *Registry) Add(name string, delta int64) {
	if delta == 0 {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.counters[name] += delta
}

func (r *Registry) Snapshot() map[string]int64 {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make(map[string]int64, len(r.counters))
	for key, value := range r.counters {
		out[key] = value
	}

	return out
}

func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(r.Snapshot())
	})
}
