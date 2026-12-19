//go:build !windows

package collector

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/galpt/cake-stats/pkg/link"
	"github.com/galpt/cake-stats/pkg/parser"
)

type sourceFunc func(ctx context.Context) ([]byte, error)

func (f sourceFunc) Read(ctx context.Context) ([]byte, error) { return f(ctx) }

func newCollector(source Source, timeout time.Duration) *Collector {
	return New(source, parser.New(link.NameClassifier{}), timeout)
}

// installTC puts a shell script named tc first in PATH.
func installTC(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tc"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestCollect(t *testing.T) {
	installTC(t, `[ "$*" = "-s qdisc" ] && echo "qdisc cake 1: dev pppoe-wan root"`)
	stats, err := newCollector(TC{}, 10*time.Second).Collect(t.Context())
	if err != nil || len(stats) != 1 || stats[0].Interface != "pppoe-wan" || stats[0].UpdatedAt.IsZero() {
		t.Errorf("got %+v, %v", stats, err)
	}
}

func TestCollect_ReportsStandardError(t *testing.T) {
	installTC(t, "echo 'Cannot open netlink socket' >&2; exit 1")
	_, err := newCollector(TC{}, 10*time.Second).Collect(t.Context())
	if err == nil || !strings.Contains(err.Error(), "Cannot open netlink socket") {
		t.Errorf("got %v", err)
	}
}

func TestCollect_StopsHungProcess(t *testing.T) {
	installTC(t, "exec sleep 60")
	_, err := newCollector(TC{}, 100*time.Millisecond).Collect(t.Context())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want %v", err, context.DeadlineExceeded)
	}
}

func TestCollect_PassesErrorOn(t *testing.T) {
	want := errors.New("no data")
	_, err := newCollector(sourceFunc(func(context.Context) ([]byte, error) { return nil, want }), time.Second).Collect(t.Context())
	if !errors.Is(err, want) {
		t.Errorf("got %v, want %v", err, want)
	}
}

func TestFind(t *testing.T) {
	existing := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(existing, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := find("no-such-tool", "/no/such/path", existing); got != existing {
		t.Errorf("got %q, want %q", got, existing)
	}
	if got := find("no-such-tool"); got != "no-such-tool" {
		t.Errorf("got %q", got)
	}
}
