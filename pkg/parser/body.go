package parser

import (
	"strings"

	"github.com/galpt/cake-stats/pkg/types"
	"github.com/galpt/cake-stats/pkg/units"
)

// lineReader stores the content of the lines that it recognises. It reports
// whether it recognised the line, given as fields, and must not retain them.
type lineReader interface {
	read(cs *types.CakeStats, fs []string) bool
}

// readBody stores the lines below the header in cs.
func readBody(cs *types.CakeStats, lines []string) {
	// The tin table accepts any line, so it has to be the last reader.
	readers := []lineReader{
		sentLine{},
		backlogLine{},
		memoryLine{},
		capacityLine{},
		sizeLine{label: "network", low: &cs.MinNetSize, high: &cs.MaxNetSize},
		sizeLine{label: "overhead-adjusted", low: &cs.MinAdjSize, high: &cs.MaxAdjSize},
		offsetLine{},
		&tinTable{},
	}
	var fs []string
	for _, line := range lines {
		fs = appendFields(fs[:0], line)
		if len(fs) == 0 {
			continue
		}
		for _, r := range readers {
			if r.read(cs, fs) {
				break
			}
		}
	}
}

// sentLine reads "Sent 10 bytes 2 pkt (dropped 0, overlimits 0 requeues 0)".
type sentLine struct{}

func (sentLine) read(cs *types.CakeStats, fs []string) bool {
	if len(fs) < 11 || fs[0] != "Sent" || fs[2] != "bytes" {
		return false
	}
	cs.SentBytes = units.Count(fs[1])
	cs.SentPkts = units.Count(fs[3])
	cs.Dropped = units.Count(strings.TrimSuffix(fs[6], ","))
	cs.Overlimits = units.Count(fs[8])
	cs.Requeues = units.Count(strings.TrimSuffix(fs[10], ")"))
	return true
}

// backlogLine reads "backlog 0b 0p requeues 0". The line starts with
// "rate 0bit 0pps" if the qdisc has a rate estimator.
type backlogLine struct{}

func (backlogLine) read(cs *types.CakeStats, fs []string) bool {
	if fs[0] == "rate" && len(fs) > 3 {
		fs = fs[3:]
	}
	if len(fs) < 4 || fs[0] != "backlog" || fs[3] != "requeues" {
		return false
	}
	cs.BacklogBytes = fs[1]
	cs.BacklogPkts = units.Count(fs[2])
	return true
}

// memoryLine reads "memory used: 238656b of 32Mb".
type memoryLine struct{}

func (memoryLine) read(cs *types.CakeStats, fs []string) bool {
	if len(fs) < 5 || fs[0] != "memory" || fs[1] != "used:" {
		return false
	}
	cs.MemoryUsed, cs.MemoryTotal = fs[2], fs[4]
	return true
}

// capacityLine reads "capacity estimate: 50Mbit". An estimate of zero means
// that there is none, so it is not stored.
type capacityLine struct{}

func (capacityLine) read(cs *types.CakeStats, fs []string) bool {
	if len(fs) < 3 || fs[0] != "capacity" || fs[1] != "estimate:" {
		return false
	}
	if fs[2] != "0bit" {
		cs.CapacityEst = fs[2]
	}
	return true
}

// sizeLine reads "min/max network layer size: 28 / 1500". CAKE starts from a
// minimum above the maximum, so such a pair means that no packet has been seen
// and is not stored.
type sizeLine struct {
	label     string
	low, high *string
}

func (l sizeLine) read(_ *types.CakeStats, fs []string) bool {
	n := len(fs)
	if n < 6 || fs[0] != "min/max" || fs[1] != l.label || fs[n-2] != "/" {
		return false
	}
	if units.Count(fs[n-3]) <= units.Count(fs[n-1]) {
		*l.low, *l.high = fs[n-3], fs[n-1]
	}
	return true
}

// offsetLine reads "average network hdr offset: 14".
type offsetLine struct{}

func (offsetLine) read(cs *types.CakeStats, fs []string) bool {
	if len(fs) < 5 || fs[0] != "average" || fs[3] != "offset:" {
		return false
	}
	cs.AvgHdrOffset = fs[4]
	return true
}

// tinTable reads the table with one column per tin. The "thresh" row is always
// the first one, so the line above it holds the names of the tins.
type tinTable struct {
	previous []string
	started  bool
}

// tinText and tinCounters map the name of each row to the field it fills.
var (
	tinText = map[string]func(t *types.CakeTier) *string{
		"thresh":   func(t *types.CakeTier) *string { return &t.Thresh },
		"target":   func(t *types.CakeTier) *string { return &t.Target },
		"interval": func(t *types.CakeTier) *string { return &t.Interval },
		"pk_delay": func(t *types.CakeTier) *string { return &t.PkDelay },
		"av_delay": func(t *types.CakeTier) *string { return &t.AvDelay },
		"sp_delay": func(t *types.CakeTier) *string { return &t.SpDelay },
		"backlog":  func(t *types.CakeTier) *string { return &t.Backlog },
	}
	tinCounters = map[string]func(t *types.CakeTier) *uint64{
		"pkts":     func(t *types.CakeTier) *uint64 { return &t.Pkts },
		"bytes":    func(t *types.CakeTier) *uint64 { return &t.Bytes },
		"way_inds": func(t *types.CakeTier) *uint64 { return &t.WayInds },
		"way_miss": func(t *types.CakeTier) *uint64 { return &t.WayMiss },
		"way_cols": func(t *types.CakeTier) *uint64 { return &t.WayCols },
		"drops":    func(t *types.CakeTier) *uint64 { return &t.Drops },
		"marks":    func(t *types.CakeTier) *uint64 { return &t.Marks },
		"ack_drop": func(t *types.CakeTier) *uint64 { return &t.AckDrop },
		"sp_flows": func(t *types.CakeTier) *uint64 { return &t.SpFlows },
		"bk_flows": func(t *types.CakeTier) *uint64 { return &t.BkFlows },
		"un_flows": func(t *types.CakeTier) *uint64 { return &t.UnFlows },
		"max_len":  func(t *types.CakeTier) *uint64 { return &t.MaxLen },
		"quantum":  func(t *types.CakeTier) *uint64 { return &t.Quantum },
	}
)

func (tt *tinTable) read(cs *types.CakeStats, fs []string) bool {
	row, values := fs[0], fs[1:]
	if !tt.started {
		if row != "thresh" {
			tt.previous = append(tt.previous[:0], fs...)
			return true
		}
		tt.started = true
		cs.Tiers = newTiers(tt.previous, len(values))
	}
	values = values[:min(len(values), len(cs.Tiers))]
	if text, ok := tinText[row]; ok {
		for i, v := range values {
			*text(&cs.Tiers[i]) = v
		}
	} else if counter, ok := tinCounters[row]; ok {
		for i, v := range values {
			*counter(&cs.Tiers[i]) = units.Count(v)
		}
	}
	return true
}

// newTiers returns count tins named after the words of the table heading.
func newTiers(words []string, count int) []types.CakeTier {
	tiers := make([]types.CakeTier, count)
	for i := range tiers {
		if len(words) == 0 {
			break
		}
		size := 1
		if len(words) > 1 && (words[0] == "Best" || words[0] == "Tin") {
			size = 2
		}
		tiers[i].Name = strings.Join(words[:size], " ")
		words = words[size:]
	}
	return tiers
}
