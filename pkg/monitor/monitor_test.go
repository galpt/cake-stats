package monitor

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/galpt/cake-stats/pkg/history"
	"github.com/galpt/cake-stats/pkg/types"
)

type collectorFunc func() ([]types.CakeStats, error)

func (f collectorFunc) Collect(context.Context) ([]types.CakeStats, error) { return f() }

type recorder struct{ published []types.StatsResponse }

func (r *recorder) Publish(s types.StatsResponse) { r.published = append(r.published, s) }

func TestPoll_FailureKeepsLastResult(t *testing.T) {
	results := []collectorFunc{
		func() ([]types.CakeStats, error) { return []types.CakeStats{{ID: "eth0"}}, nil },
		func() ([]types.CakeStats, error) { return nil, errors.New("tc is missing") },
		func() ([]types.CakeStats, error) { return nil, errors.New("tc is missing") },
		func() ([]types.CakeStats, error) { var s []int; return nil, errors.New(string(rune(s[1]))) },
		func() ([]types.CakeStats, error) { return []types.CakeStats{}, nil },
	}
	var log bytes.Buffer
	out := &recorder{}
	calls := 0
	m := New(collectorFunc(func() ([]types.CakeStats, error) { calls++; return results[calls-1]() }),
		out, history.NewStore(5), time.Second, zerolog.New(&log))
	for range results {
		m.poll(t.Context())
	}

	for i, wantError := range []string{"", "tc is missing", "tc is missing", "internal error: runtime error: index out of range", ""} {
		got := out.published[i]
		if !strings.HasPrefix(got.Error, wantError) || (wantError == "") != (got.Error == "") {
			t.Errorf("poll %d: error %q, want %q", i, got.Error, wantError)
		}
		if i < 4 && (len(got.Interfaces) != 1 || got.UpdatedAt == 0) {
			t.Errorf("poll %d: the last good result was lost: %+v", i, got)
		}
	}
	if latest := m.Latest(); len(latest.Interfaces) != 0 || latest.IntervalMs != 1000 || latest.HistoryCapacity != 5 {
		t.Errorf("latest: %+v", latest)
	}
	if lines := strings.Count(log.String(), "\n"); lines != 3 {
		t.Errorf("%d log lines, want 3:\n%s", lines, &log)
	}
	if !strings.Contains(log.String(), "index out of range") {
		t.Errorf("the log does not explain the panic:\n%s", &log)
	}
}

func TestRun_StopsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	polls := make(chan struct{}, 100)
	m := New(collectorFunc(func() ([]types.CakeStats, error) { polls <- struct{}{}; return nil, nil }),
		&recorder{}, history.NewStore(5), time.Millisecond, zerolog.Nop())
	done := make(chan struct{})
	go func() { m.Run(ctx); close(done) }()
	for range 3 {
		<-polls
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
}
