// Package monitor polls CAKE at a fixed interval and publishes the results.
package monitor

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/galpt/cake-stats/pkg/history"
	"github.com/galpt/cake-stats/pkg/types"
)

// Collector returns the CAKE instances that exist now.
type Collector interface {
	Collect(ctx context.Context) ([]types.CakeStats, error)
}

// Publisher receives the result of every poll.
type Publisher interface {
	Publish(types.StatsResponse)
}

// Monitor polls a collector. Run must be called once at most, and the other
// methods are safe for concurrent use.
type Monitor struct {
	collector Collector
	publisher Publisher
	history   *history.Store
	interval  time.Duration
	log       zerolog.Logger

	mu     sync.RWMutex
	latest types.StatsResponse
}

// New returns a monitor that keeps its samples in store.
func New(c Collector, p Publisher, store *history.Store, interval time.Duration, log zerolog.Logger) *Monitor {
	return &Monitor{
		collector: c,
		publisher: p,
		history:   store,
		interval:  interval,
		log:       log,
		latest: types.StatsResponse{
			Interfaces:      []types.CakeStats{},
			IntervalMs:      interval.Milliseconds(),
			HistoryCapacity: store.Capacity(),
		},
	}
}

// Run polls until ctx is cancelled.
func (m *Monitor) Run(ctx context.Context) {
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()
	for {
		m.poll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Latest returns the result of the last poll.
func (m *Monitor) Latest() types.StatsResponse {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.latest
}

// History returns the recent samples of every instance.
func (m *Monitor) History() types.HistoryResponse {
	return m.history.Snapshot()
}

func (m *Monitor) poll(ctx context.Context) {
	stats, err := m.collect(ctx)
	if ctx.Err() != nil {
		return
	}
	next := m.Latest()
	previousError := next.Error
	if err != nil {
		next.Error = err.Error()
	} else {
		now := time.Now()
		m.history.Record(stats, now)
		next.Interfaces, next.UpdatedAt, next.Error = stats, history.UnixSeconds(now), ""
	}
	m.logChange(previousError, next.Error)

	m.mu.Lock()
	m.latest = next
	m.mu.Unlock()
	m.publisher.Publish(next)
}

// collect turns a panic into an error, so that one unexpected reply from tc
// does not end the service.
func (m *Monitor) collect(ctx context.Context) (stats []types.CakeStats, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("internal error: %v", r)
		}
	}()
	return m.collector.Collect(ctx)
}

// logChange reports an error once, rather than on every poll.
func (m *Monitor) logChange(before, after string) {
	switch {
	case before == after:
	case after == "":
		m.log.Info().Msg("polling has recovered")
	default:
		m.log.Error().Str("error", after).Msg("polling has failed")
	}
}
