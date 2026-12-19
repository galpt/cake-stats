package server

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/galpt/cake-stats/pkg/types"
	"github.com/galpt/cake-stats/pkg/web"
)

type fakeMonitor struct{}

func (fakeMonitor) Latest() types.StatsResponse {
	return types.StatsResponse{Interfaces: []types.CakeStats{{ID: "<b>", Interface: "<b>", Tiers: []types.CakeTier{}}}}
}

func (fakeMonitor) History() types.HistoryResponse {
	return types.HistoryResponse{"__proto__": {{T: 1.5, Tx: 2}}}
}

// start runs a server and returns its URL and a function that stops it.
func start(t *testing.T, hub *Hub) (url string, stop func() error) {
	t.Helper()
	page, err := web.NewPage()
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		listener, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- New(fakeMonitor{}, hub, page).Run(ctx, address) }()
	for range 100 {
		if conn, err := net.Dial("tcp", address); err == nil {
			conn.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	return "http://" + address, func() error { cancel(); return <-done }
}

func get(t *testing.T, url string, header ...string) (*http.Response, string) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(header) == 2 {
		request.Header.Set(header[0], header[1])
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, string(body)
}

func TestEndpoints(t *testing.T) {
	url, stop := start(t, NewHub())

	page, body := get(t, url+"/")
	if page.StatusCode != http.StatusOK || !strings.HasPrefix(body, "<!doctype html>") || page.Header.Get("Content-Security-Policy") == "" {
		t.Errorf("page: %v", page)
	}
	if cached, body := get(t, url+"/", "If-None-Match", page.Header.Get("ETag")); cached.StatusCode != http.StatusNotModified || body != "" {
		t.Errorf("cached page: %v", cached)
	}

	var stats types.StatsResponse
	if _, body := get(t, url+"/api/stats"); json.Unmarshal([]byte(body), &stats) != nil || stats.Interfaces[0].Interface != "<b>" {
		t.Errorf("stats: %s", body)
	}
	if _, body := get(t, url+"/api/history"); body != `{"__proto__":[{"t":1.5,"tx":2,"av":0,"pk":0,"dr":0}]}` {
		t.Errorf("history: %s", body)
	}
	if missing, _ := get(t, url+"/missing"); missing.StatusCode != http.StatusNotFound {
		t.Errorf("missing file: %v", missing)
	}
	if err := stop(); err != nil {
		t.Error(err)
	}
}

// TestEventsEndOnShutdown checks that an open event stream receives messages
// and does not delay the shutdown.
func TestEventsEndOnShutdown(t *testing.T) {
	hub := NewHub()
	hub.Publish(types.StatsResponse{Error: "first"})
	url, stop := start(t, hub)

	response, err := http.Get(url + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	lines := bufio.NewScanner(response.Body)
	next := func() string {
		for lines.Scan() {
			if strings.HasPrefix(lines.Text(), "data: ") {
				return lines.Text()
			}
		}
		return ""
	}
	if event := next(); !strings.Contains(event, "first") {
		t.Errorf("first event: %q", event)
	}
	hub.Publish(types.StatsResponse{Error: "second"})
	if event := next(); !strings.Contains(event, "second") {
		t.Errorf("second event: %q", event)
	}

	began := time.Now()
	if err := stop(); err != nil {
		t.Error(err)
	}
	if took := time.Since(began); took >= shutdownTimeout {
		t.Errorf("the shutdown took %v", took)
	}
	if event := next(); event != "" {
		t.Errorf("event after the shutdown: %q", event)
	}
}

func TestRun_ReportsUnusableAddress(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	page, err := web.NewPage()
	if err != nil {
		t.Fatal(err)
	}
	if err := New(fakeMonitor{}, NewHub(), page).Run(t.Context(), listener.Addr().String()); err == nil {
		t.Error("no error for an address in use")
	}
}

func TestHub_SlowSubscriberGetsNewest(t *testing.T) {
	hub := NewHub()
	events := hub.subscribe()
	for _, text := range []string{"one", "two", "three"} {
		hub.Publish(types.StatsResponse{Error: text})
	}
	if event := string(<-events); !strings.Contains(event, "three") {
		t.Errorf("got %s", event)
	}
	hub.unsubscribe(events)
	hub.Publish(types.StatsResponse{})
	if len(events) != 0 {
		t.Error("an event was sent after the subscription ended")
	}
	hub.Close()
	if _, open := <-hub.subscribe(); open {
		t.Error("a closed hub accepted a subscription")
	}
	hub.Publish(types.StatsResponse{})
}
