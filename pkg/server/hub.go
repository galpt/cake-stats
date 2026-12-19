package server

import (
	"sync"

	"github.com/mailru/easyjson"

	"github.com/galpt/cake-stats/pkg/types"
)

// Hub distributes server-sent events to its subscribers. It implements
// monitor.Publisher and is safe for concurrent use.
type Hub struct {
	mu     sync.Mutex
	subs   map[chan []byte]struct{}
	last   []byte
	closed bool
}

// NewHub returns a hub without subscribers.
func NewHub() *Hub {
	return &Hub{subs: make(map[chan []byte]struct{})}
}

// Publish sends a message to every subscriber. A subscriber that is too slow
// gets only the newest message.
func (h *Hub) Publish(message types.StatsResponse) {
	payload, err := easyjson.Marshal(&message)
	if err != nil {
		return
	}
	event := make([]byte, 0, len(payload)+len("data: \n\n"))
	event = append(event, "data: "...)
	event = append(event, payload...)
	event = append(event, "\n\n"...)

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.last = event
	for ch := range h.subs {
		select {
		case <-ch:
		default:
		}
		ch <- event
	}
}

// subscribe returns a channel that receives the last event, if any, and then
// every new one. The channel is closed along with the hub.
func (h *Hub) subscribe() chan []byte {
	ch := make(chan []byte, 1)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		close(ch)
		return ch
	}
	if h.last != nil {
		ch <- h.last
	}
	h.subs[ch] = struct{}{}
	return ch
}

func (h *Hub) unsubscribe(ch chan []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.subs, ch)
}

// Close ends every subscription.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for ch := range h.subs {
		close(ch)
		delete(h.subs, ch)
	}
}
