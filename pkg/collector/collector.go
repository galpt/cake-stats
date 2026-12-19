// Package collector obtains the statistics of CAKE instances from the kernel.
package collector

import (
	"context"
	"time"

	"github.com/galpt/cake-stats/pkg/parser"
	"github.com/galpt/cake-stats/pkg/types"
)

// Source provides text in the format of "tc -s qdisc".
type Source interface {
	Read(ctx context.Context) ([]byte, error)
}

// Collector parses what a source provides.
type Collector struct {
	source  Source
	parser  *parser.Parser
	timeout time.Duration
}

// New returns a collector that waits for the source no longer than timeout.
func New(source Source, p *parser.Parser, timeout time.Duration) *Collector {
	return &Collector{source: source, parser: p, timeout: timeout}
}

// Collect returns the CAKE instances that exist now.
func (c *Collector) Collect(ctx context.Context) ([]types.CakeStats, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	output, err := c.source.Read(ctx)
	if err != nil {
		return nil, err
	}
	return c.parser.Parse(output, time.Now()), nil
}
