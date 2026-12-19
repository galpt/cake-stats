// Package server provides the web interface and the HTTP API.
package server

import (
	"bufio"
	"context"
	"encoding/json"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"

	"github.com/galpt/cake-stats/pkg/types"
	"github.com/galpt/cake-stats/pkg/web"
)

const (
	// keepAlive is the longest silence on an event stream. Writing something
	// is the only way to notice that a client has gone.
	keepAlive = 15 * time.Second

	shutdownTimeout = 3 * time.Second
)

// Monitor provides the data of the API.
type Monitor interface {
	Latest() types.StatsResponse
	History() types.HistoryResponse
}

// Server answers HTTP requests.
type Server struct {
	app     *fiber.App
	monitor Monitor
	hub     *Hub
	page    *web.Page
}

// New returns a server that streams the events of hub.
func New(monitor Monitor, hub *Hub, page *web.Page) *Server {
	s := &Server{
		app:     fiber.New(fiber.Config{ServerHeader: "cake-stats"}),
		monitor: monitor,
		hub:     hub,
		page:    page,
	}
	s.app.Use(recover.New())
	s.app.Get("/", s.servePage)
	s.app.Get("/api/stats", s.serveStats)
	s.app.Get("/api/history", s.serveHistory)
	s.app.Get("/events", s.serveEvents)
	return s
}

// Run serves requests on address until ctx is cancelled.
func (s *Server) Run(ctx context.Context, address string) error {
	stop := context.AfterFunc(ctx, func() {
		s.hub.Close()
		_ = s.app.ShutdownWithTimeout(shutdownTimeout)
	})
	defer stop()
	return s.app.Listen(address, fiber.ListenConfig{
		DisableStartupMessage: true,
		ListenerNetwork:       fiber.NetworkTCP,
	})
}

func (s *Server) servePage(c fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-cache")
	c.Set(fiber.HeaderETag, s.page.ETag)
	if c.Get(fiber.HeaderIfNoneMatch) == s.page.ETag {
		return c.SendStatus(fiber.StatusNotModified)
	}
	c.Set(fiber.HeaderContentType, "text/html; charset=utf-8")
	c.Set(fiber.HeaderContentSecurityPolicy, s.page.Policy)
	c.Set(fiber.HeaderXContentTypeOptions, "nosniff")
	return c.Send(s.page.HTML)
}

func (s *Server) serveStats(c fiber.Ctx) error {
	return sendJSON(c, s.monitor.Latest())
}

func (s *Server) serveHistory(c fiber.Ctx) error {
	return sendJSON(c, s.monitor.History())
}

func sendJSON(c fiber.Ctx, value any) error {
	body, err := json.Marshal(value)
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	c.Set(fiber.HeaderContentType, "application/json; charset=utf-8")
	return c.Send(body)
}

func (s *Server) serveEvents(c fiber.Ctx) error {
	c.Set(fiber.HeaderContentType, "text/event-stream")
	c.Set(fiber.HeaderCacheControl, "no-cache")
	c.Set("X-Accel-Buffering", "no") // Tells nginx not to delay events.
	return c.SendStreamWriter(s.streamEvents)
}

func (s *Server) streamEvents(w *bufio.Writer) {
	events := s.hub.subscribe()
	defer s.hub.unsubscribe(events)
	timer := time.NewTicker(keepAlive)
	defer timer.Stop()

	send := func(event []byte) bool {
		_, _ = w.Write(event) // Flush returns the error of an earlier write.
		return w.Flush() == nil
	}
	// The comment makes the client see the headers at once.
	for ok := send([]byte(": connected\n\n")); ok; {
		select {
		case event, open := <-events:
			ok = open && send(event)
			timer.Reset(keepAlive)
		case <-timer.C:
			ok = send([]byte(": keep-alive\n\n"))
		}
	}
}
