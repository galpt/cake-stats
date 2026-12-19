// Command cake-stats serves a web page with live statistics of CAKE.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/rs/zerolog"

	"github.com/galpt/cake-stats/pkg/collector"
	"github.com/galpt/cake-stats/pkg/history"
	"github.com/galpt/cake-stats/pkg/link"
	"github.com/galpt/cake-stats/pkg/monitor"
	"github.com/galpt/cake-stats/pkg/parser"
	"github.com/galpt/cake-stats/pkg/server"
	"github.com/galpt/cake-stats/pkg/web"
)

// Version is set at build time with -ldflags "-X main.Version=v1.2.3".
var Version = "dev"

const (
	minInterval = 10 * time.Millisecond
	// minTimeout is how long a slow device may take to run tc, even if the
	// interval is shorter.
	minTimeout = 5 * time.Second
)

// config holds the command-line options.
type config struct {
	host     string
	port     int
	interval time.Duration
	history  int
}

func (c config) validate() error {
	switch {
	case c.port < 1 || c.port > 65535:
		return fmt.Errorf("-port must be in the range 1–65535, not %d", c.port)
	case c.interval < minInterval:
		return fmt.Errorf("-interval must be at least %v, not %v", minInterval, c.interval)
	case c.history < history.MinCapacity:
		return fmt.Errorf("-history must be at least %d, not %d", history.MinCapacity, c.history)
	}
	return nil
}

func (c config) address() string {
	return net.JoinHostPort(c.host, strconv.Itoa(c.port))
}

func main() {
	var c config
	flag.StringVar(&c.host, "host", "0.0.0.0", "`address` to listen on")
	flag.IntVar(&c.port, "port", 11112, "TCP `port` to listen on")
	flag.DurationVar(&c.interval, "interval", 100*time.Millisecond, "`time` between polls")
	flag.IntVar(&c.history, "history", 300, "`number` of samples to keep per CAKE instance")
	version := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *version {
		fmt.Println("cake-stats", Version)
		return
	}
	if err := errors.Join(c.validate(), unexpectedArguments()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		flag.Usage()
		os.Exit(2)
	}

	log := zerolog.New(os.Stderr).With().Timestamp().Str("version", Version).Logger()
	if err := run(c, log); err != nil {
		log.Fatal().Err(err).Msg("the server has failed")
	}
	log.Info().Msg("stopped")
}

func unexpectedArguments() error {
	if flag.NArg() > 0 {
		return fmt.Errorf("unexpected argument: %q", flag.Arg(0))
	}
	return nil
}

func run(c config, log zerolog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	page, err := web.NewPage()
	if err != nil {
		return err
	}
	source := collector.New(collector.TC{}, parser.New(link.NewClassifier()), max(c.interval, minTimeout))
	hub := server.NewHub()
	mon := monitor.New(source, hub, history.NewStore(c.history), c.interval, log)
	go mon.Run(ctx)

	log.Info().Str("address", c.address()).Stringer("interval", c.interval).Msg("starting")
	return server.New(mon, hub, page).Run(ctx, c.address())
}
