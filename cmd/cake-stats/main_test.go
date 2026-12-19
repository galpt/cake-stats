package main

import (
	"testing"
	"time"
)

func TestConfig(t *testing.T) {
	valid := config{host: "::1", port: 80, interval: time.Second, history: 300}
	if err := valid.validate(); err != nil {
		t.Error(err)
	}
	if got := valid.address(); got != "[::1]:80" {
		t.Errorf("address = %q", got)
	}
	for name, change := range map[string]func(*config){
		"port of zero":      func(c *config) { c.port = 0 },
		"port too high":     func(c *config) { c.port = 65536 },
		"interval of zero":  func(c *config) { c.interval = 0 },
		"negative interval": func(c *config) { c.interval = -time.Second },
		"history too short": func(c *config) { c.history = 1 },
	} {
		c := valid
		change(&c)
		if c.validate() == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
