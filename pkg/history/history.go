// Package history derives rates from successive statistics and keeps the recent
// samples of every CAKE instance.
package history

import (
	"strings"
	"sync"
	"time"

	"github.com/galpt/cake-stats/pkg/types"
	"github.com/galpt/cake-stats/pkg/units"
)

// MinCapacity is the smallest number of samples that can form a line.
const MinCapacity = 2

// Store holds the history of every CAKE instance. It is safe for concurrent use.
type Store struct {
	mu       sync.RWMutex
	tracks   map[string]*track
	capacity int
}

// NewStore returns a store that keeps up to capacity samples per instance.
func NewStore(capacity int) *Store {
	return &Store{
		tracks:   make(map[string]*track),
		capacity: max(capacity, MinCapacity),
	}
}

// Capacity returns the number of samples kept per instance.
func (s *Store) Capacity() int {
	return s.capacity
}

// Record fills in the computed fields of stats, which were collected at now,
// and adds a sample to each instance. Instances absent from stats are dropped.
func (s *Store) Record(stats []types.CakeStats, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	active := make(map[string]*track, len(stats))
	for i := range stats {
		cs := &stats[i]
		cs.MaxAvDelayMs, cs.MaxPkDelayMs = longestDelays(cs.Tiers)
		next := newReading(cs, now)

		tr, known := s.tracks[cs.ID]
		if known && tr.last.handle == next.handle {
			cs.TxBytesPerS, cs.DropsPerS = next.ratesSince(tr.last)
			tr.samples.push(types.HistorySample{
				T:  UnixSeconds(now),
				Tx: cs.TxBytesPerS,
				Av: cs.MaxAvDelayMs,
				Pk: cs.MaxPkDelayMs,
				Dr: cs.DropsPerS,
			})
		} else if !known {
			tr = &track{samples: newRing(s.capacity)}
		}
		tr.last = next
		active[strings.Clone(cs.ID)] = tr
	}
	s.tracks = active
}

// Snapshot returns a copy of all samples.
func (s *Store) Snapshot() types.HistoryResponse {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(types.HistoryResponse, len(s.tracks))
	for id, tr := range s.tracks {
		out[id] = tr.samples.ordered()
	}
	return out
}

// UnixSeconds converts t to the form used by types.HistorySample.
func UnixSeconds(t time.Time) float64 {
	return float64(t.UnixMilli()) / 1000
}

// track is the history of one instance.
type track struct {
	last    reading
	samples *ring
}

// reading holds the counters of an instance at one moment. The handle tells
// apart a qdisc and its replacement, whose counters start from zero.
type reading struct {
	at      time.Time
	handle  string
	bytes   uint64
	dropped uint64
}

func newReading(cs *types.CakeStats, now time.Time) reading {
	r := reading{at: now, handle: strings.Clone(cs.Handle), bytes: cs.SentBytes, dropped: cs.Dropped}
	if r.bytes == 0 {
		for i := range cs.Tiers {
			r.bytes += cs.Tiers[i].Bytes
		}
	}
	return r
}

func (r reading) ratesSince(earlier reading) (bytesPerS, dropsPerS float64) {
	elapsed := r.at.Sub(earlier.at).Seconds()
	if elapsed <= 0 {
		return 0, 0
	}
	return increase(earlier.bytes, r.bytes) / elapsed, increase(earlier.dropped, r.dropped) / elapsed
}

// increase returns zero if the counter was reset.
func increase(before, after uint64) float64 {
	if after < before {
		return 0
	}
	return float64(after - before)
}

func longestDelays(tiers []types.CakeTier) (average, peak float64) {
	for i := range tiers {
		average = max(average, units.Milliseconds(tiers[i].AvDelay))
		peak = max(peak, units.Milliseconds(tiers[i].PkDelay))
	}
	return average, peak
}

// ring is a circular buffer that overwrites its oldest sample when full.
type ring struct {
	samples []types.HistorySample
	next    int
	full    bool
}

func newRing(capacity int) *ring {
	return &ring{samples: make([]types.HistorySample, capacity)}
}

func (r *ring) push(s types.HistorySample) {
	r.samples[r.next] = s
	r.next++
	if r.next == len(r.samples) {
		r.next, r.full = 0, true
	}
}

// ordered returns a copy of the samples, oldest first.
func (r *ring) ordered() []types.HistorySample {
	if !r.full {
		return append([]types.HistorySample{}, r.samples[:r.next]...)
	}
	out := make([]types.HistorySample, 0, len(r.samples))
	out = append(out, r.samples[r.next:]...)
	return append(out, r.samples[:r.next]...)
}
