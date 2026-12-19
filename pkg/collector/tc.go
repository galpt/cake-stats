package collector

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// TC is a Source that runs the tc utility of iproute2.
type TC struct{}

// Read implements Source.
func (TC) Read(ctx context.Context) ([]byte, error) {
	cmd := exec.CommandContext(ctx, find("tc", "/sbin/tc", "/usr/sbin/tc"), "-s", "qdisc")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.WaitDelay = time.Second
	output, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("tc -s qdisc: %w", ctx.Err())
	}
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return nil, fmt.Errorf("tc -s qdisc: %w: %s", err, bytes.TrimSpace(exit.Stderr))
	}
	if err != nil {
		return nil, fmt.Errorf("tc -s qdisc: %w", err)
	}
	return output, nil
}

// find returns name if it is in PATH, or else the first path that exists. The
// PATH of an unprivileged user often lacks the sbin directories.
func find(name string, paths ...string) string {
	if _, err := exec.LookPath(name); err == nil {
		return name
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return name
}
