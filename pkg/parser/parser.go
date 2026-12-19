// Package parser extracts the configuration and statistics of CAKE instances
// from the output of "tc -s qdisc".
package parser

import (
	"strings"
	"time"

	"github.com/galpt/cake-stats/pkg/link"
	"github.com/galpt/cake-stats/pkg/types"
)

// Parser converts the output of "tc -s qdisc". It has no limit on the number
// of qdiscs, tins or interfaces.
type Parser struct {
	links link.Classifier
}

// New returns a parser that uses links to detect ingress shaping.
func New(links link.Classifier) *Parser {
	return &Parser{links: links}
}

// Parse returns one entry per CAKE instance, in the order printed by tc. The
// queues of a multi-queue CAKE (cake_mq) are merged into a single entry.
func (p *Parser) Parse(output []byte, now time.Time) []types.CakeStats {
	var found []instance
	parents := make(map[queueKey]*multiQueue)

	for _, b := range splitBlocks(string(output)) {
		switch b.header.kind {
		case kindCake:
			found = append(found, newSingle(b))
		case kindCakeMQ:
			mq := &multiQueue{single: *newSingle(b)}
			parents[mq.key()] = mq
			found = append(found, mq)
		}
	}

	stats := make([]types.CakeStats, 0, len(found))
	for _, inst := range found {
		if mq, ok := parents[inst.parentKey()]; ok {
			mq.adopt(inst)
		}
	}
	for _, inst := range found {
		if _, merged := parents[inst.parentKey()]; merged {
			continue
		}
		cs := inst.stats()
		if inst.shapesIngress(p.links) {
			cs.Direction = directionIngress
		}
		cs.UpdatedAt = now
		stats = append(stats, cs)
	}
	return stats
}

// block is the part of the output that describes one qdisc.
type block struct {
	header header
	body   []string
}

// splitBlocks groups the lines of the output by qdisc, and leaves out the body
// of the qdiscs other than CAKE. A block starts at a line
// that begins with "qdisc", as every other line is indented or empty.
func splitBlocks(output string) []block {
	var blocks []block
	for line := range strings.Lines(output) {
		if strings.HasPrefix(line, "qdisc ") {
			blocks = append(blocks, block{header: parseHeader(strings.TrimSpace(line))})
		} else if n := len(blocks); n > 0 && blocks[n-1].header.isCake() {
			blocks[n-1].body = append(blocks[n-1].body, line)
		}
	}
	return blocks
}
