package parser

import (
	"strings"

	"github.com/galpt/cake-stats/pkg/link"
	"github.com/galpt/cake-stats/pkg/types"
	"github.com/galpt/cake-stats/pkg/units"
)

// instance is a CAKE qdisc of any kind.
type instance interface {
	// stats returns the configuration and statistics.
	stats() types.CakeStats
	// parentKey returns the key of the qdisc that this one is attached to.
	parentKey() queueKey
	// shapesIngress reports whether the device carries redirected ingress
	// traffic. Some versions of tc do not print the "ingress" option.
	shapesIngress(links link.Classifier) bool
}

// queueKey identifies a qdisc. Handles are unique only within a device.
type queueKey struct {
	device string
	handle string
}

// single is a CAKE qdisc with one queue.
type single struct {
	header header
	data   types.CakeStats
}

func newSingle(b block) *single {
	s := &single{header: b.header}
	b.header.apply(&s.data)
	readBody(&s.data, b.body)
	return s
}

func (s *single) stats() types.CakeStats {
	cs := s.data
	if cs.Tiers == nil {
		cs.Tiers = []types.CakeTier{}
	}
	return cs
}

func (s *single) key() queueKey {
	return queueKey{s.header.device, s.header.handle}
}

func (s *single) parentKey() queueKey {
	if s.header.parent == "" {
		return queueKey{}
	}
	major, _, _ := strings.Cut(s.header.parent, ":")
	if major == "" {
		// tc prints a class of the qdisc "0:" as ":1".
		major = "0"
	}
	return queueKey{s.header.device, major}
}

func (s *single) shapesIngress(links link.Classifier) bool {
	return links.IsIFB(s.header.device)
}

// multiQueue is a cake_mq qdisc. It behaves like the embedded single, but takes
// its statistics from the CAKE qdiscs attached to it, one per hardware queue.
type multiQueue struct {
	single
	queues []types.CakeStats
}

func (mq *multiQueue) adopt(queue instance) {
	mq.queues = append(mq.queues, queue.stats())
}

// stats merges the queues. Counters are added, delays and sizes are reduced to
// their extremes, and the shared configuration is taken from the first queue.
func (mq *multiQueue) stats() types.CakeStats {
	if len(mq.queues) == 0 {
		return mq.single.stats()
	}
	own := mq.data
	out := mq.queues[0]
	out.ID, out.Interface, out.Handle, out.Parent = own.ID, own.Interface, own.Handle, own.Parent
	out.RawHeader = own.RawHeader
	if own.Direction == directionIngress {
		out.Direction = directionIngress
	}

	backlog, used, total := units.Bytes(out.BacklogBytes), units.Bytes(out.MemoryUsed), units.Bytes(out.MemoryTotal)
	tiers := append([]types.CakeTier{}, out.Tiers...)
	for _, q := range mq.queues[1:] {
		out.SentBytes += q.SentBytes
		out.SentPkts += q.SentPkts
		out.Dropped += q.Dropped
		out.Overlimits += q.Overlimits
		out.Requeues += q.Requeues
		out.BacklogPkts += q.BacklogPkts
		backlog += units.Bytes(q.BacklogBytes)
		used += units.Bytes(q.MemoryUsed)
		total += units.Bytes(q.MemoryTotal)
		mergeRange(&out.MinNetSize, &out.MaxNetSize, q.MinNetSize, q.MaxNetSize)
		mergeRange(&out.MinAdjSize, &out.MaxAdjSize, q.MinAdjSize, q.MaxAdjSize)
		tiers = mergeTiers(tiers, q.Tiers)
	}
	out.BacklogBytes = units.FormatBytes(backlog)
	if out.MemoryUsed != "" {
		out.MemoryUsed, out.MemoryTotal = units.FormatBytes(used), units.FormatBytes(total)
	}
	out.Tiers = tiers
	return out
}

// mergeRange widens the range between low and high to include the other one.
// An empty range belongs to a queue that has not seen a packet.
func mergeRange(low, high *string, otherLow, otherHigh string) {
	if otherLow == "" {
		return
	}
	if *low == "" || units.Count(otherLow) < units.Count(*low) {
		*low = otherLow
	}
	if units.Count(otherHigh) > units.Count(*high) {
		*high = otherHigh
	}
}

func mergeTiers(sum, tiers []types.CakeTier) []types.CakeTier {
	for i := range tiers {
		if i == len(sum) {
			return append(sum, tiers[i:]...)
		}
		mergeTier(&sum[i], &tiers[i])
	}
	return sum
}

func mergeTier(sum, t *types.CakeTier) {
	sum.Backlog = units.FormatBytes(units.Bytes(sum.Backlog) + units.Bytes(t.Backlog))
	sum.PkDelay = longest(sum.PkDelay, t.PkDelay)
	sum.AvDelay = longest(sum.AvDelay, t.AvDelay)
	sum.SpDelay = longest(sum.SpDelay, t.SpDelay)
	sum.Pkts += t.Pkts
	sum.Bytes += t.Bytes
	sum.WayInds += t.WayInds
	sum.WayMiss += t.WayMiss
	sum.WayCols += t.WayCols
	sum.Drops += t.Drops
	sum.Marks += t.Marks
	sum.AckDrop += t.AckDrop
	sum.SpFlows += t.SpFlows
	sum.BkFlows += t.BkFlows
	sum.UnFlows += t.UnFlows
	sum.MaxLen = max(sum.MaxLen, t.MaxLen)
}

func longest(a, b string) string {
	if units.Milliseconds(b) > units.Milliseconds(a) {
		return b
	}
	return a
}
