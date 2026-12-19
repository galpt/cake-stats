package history

import (
	"testing"
	"time"

	"github.com/galpt/cake-stats/pkg/types"
)

var start = time.Unix(1000, 0)

// record adds one instance to the store and returns its computed fields.
func record(s *Store, at time.Duration, cs types.CakeStats) types.CakeStats {
	stats := []types.CakeStats{cs}
	s.Record(stats, start.Add(at))
	return stats[0]
}

func TestRates(t *testing.T) {
	s := NewStore(10)
	first := record(s, 0, types.CakeStats{ID: "eth0", SentBytes: 1000, Dropped: 1, Tiers: []types.CakeTier{
		{AvDelay: "2ms", PkDelay: "300us"}, {AvDelay: "100us", PkDelay: "1s"},
	}})
	if first.TxBytesPerS != 0 || first.MaxAvDelayMs != 2 || first.MaxPkDelayMs != 1000 {
		t.Errorf("first reading: %+v", first)
	}
	second := record(s, 100*time.Millisecond, types.CakeStats{ID: "eth0", SentBytes: 1500, Dropped: 2})
	if second.TxBytesPerS != 5000 || second.DropsPerS != 10 {
		t.Errorf("second reading: %+v", second)
	}
	samples := s.Snapshot()["eth0"]
	if len(samples) != 1 || samples[0].T != 1000.1 || samples[0].Tx != 5000 {
		t.Errorf("samples: %+v", samples)
	}
}

func TestRates_FromTinsWithoutTotal(t *testing.T) {
	s := NewStore(10)
	tins := func(n uint64) []types.CakeTier { return []types.CakeTier{{Bytes: n}, {Bytes: n}} }
	record(s, 0, types.CakeStats{ID: "eth0", Tiers: tins(10)})
	if cs := record(s, time.Second, types.CakeStats{ID: "eth0", Tiers: tins(60)}); cs.TxBytesPerS != 100 {
		t.Errorf("rate = %v, want 100", cs.TxBytesPerS)
	}
}

func TestRates_ZeroAfterReset(t *testing.T) {
	s := NewStore(10)
	record(s, 0, types.CakeStats{ID: "eth0", Handle: "1", SentBytes: 1000, Dropped: 10})
	if cs := record(s, time.Second, types.CakeStats{ID: "eth0", Handle: "1", SentBytes: 5}); cs.TxBytesPerS != 0 || cs.DropsPerS != 0 {
		t.Errorf("counters were reset: %+v", cs)
	}
	if cs := record(s, 2*time.Second, types.CakeStats{ID: "eth0", Handle: "2", SentBytes: 9000}); cs.TxBytesPerS != 0 {
		t.Errorf("the qdisc was replaced: %+v", cs)
	}
	if cs := record(s, 2*time.Second, types.CakeStats{ID: "eth0", Handle: "2", SentBytes: 9999}); cs.TxBytesPerS != 0 {
		t.Errorf("no time has passed: %+v", cs)
	}
}

func TestInstancesOnOneInterfaceAreSeparate(t *testing.T) {
	s := NewStore(10)
	for i := range 2 {
		s.Record([]types.CakeStats{
			{ID: "eth0 :1", Interface: "eth0", SentBytes: uint64(i) * 100},
			{ID: "eth0 :2", Interface: "eth0", SentBytes: uint64(i) * 700},
		}, start.Add(time.Duration(i)*time.Second))
	}
	snapshot := s.Snapshot()
	if snapshot["eth0 :1"][0].Tx != 100 || snapshot["eth0 :2"][0].Tx != 700 {
		t.Errorf("snapshot: %+v", snapshot)
	}
}

func TestAbsentInstanceIsDropped(t *testing.T) {
	s := NewStore(10)
	record(s, 0, types.CakeStats{ID: "eth0"})
	record(s, time.Second, types.CakeStats{ID: "eth0"})
	s.Record(nil, start.Add(2*time.Second))
	if snapshot := s.Snapshot(); len(snapshot) != 0 {
		t.Errorf("snapshot: %+v", snapshot)
	}
}

func TestRingKeepsNewestInOrder(t *testing.T) {
	for _, count := range []int{0, 1, 2, 3, 4, 7} {
		r := newRing(3)
		for i := range count {
			r.push(types.HistorySample{T: float64(i)})
		}
		samples := r.ordered()
		if want := min(count, 3); len(samples) != want {
			t.Fatalf("%d pushed: %d kept, want %d", count, len(samples), want)
		}
		for i, sample := range samples {
			if want := float64(count - len(samples) + i); sample.T != want {
				t.Errorf("%d pushed: sample %d is %v, want %v", count, i, sample.T, want)
			}
		}
	}
}

func TestCapacityHasMinimum(t *testing.T) {
	if got := NewStore(-1).Capacity(); got != MinCapacity {
		t.Errorf("capacity = %d, want %d", got, MinCapacity)
	}
}

func BenchmarkRecord(b *testing.B) {
	s := NewStore(300)
	stats := []types.CakeStats{{ID: "eth0"}, {ID: "ifb4eth0"}}
	now := start
	b.ReportAllocs()
	for b.Loop() {
		now = now.Add(time.Second)
		s.Record(stats, now)
	}
}
