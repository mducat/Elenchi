// Package live fans out the database's `debate_changed` notifications (migration 0008)
// to the processes that follow debates: browsers through the API's event stream, and
// the worker, which keeps the graph projection fresh.
//
// One dedicated connection LISTENs; every subscriber gets coalesced change sets, so a
// burst of writes (a reviewed breakdown creates dozens of rows) costs one refresh.
package live

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const Channel = "debate_changed"

// Change is what happened to one debate since the last delivery.
type Change struct {
	Debate uuid.UUID `json:"debate"`
	What   []string  `json:"what"` // tables touched, e.g. ["inference","conflict"]
}

type subscriber struct {
	debate uuid.UUID // uuid.Nil = every debate
	ch     chan Change
}

// Hub receives notifications and hands them to subscribers.
type Hub struct {
	URL      string
	Log      *slog.Logger
	Coalesce time.Duration // default 300ms

	mu      sync.Mutex
	subs    map[*subscriber]struct{}
	pending map[uuid.UUID]map[string]bool
	timer   *time.Timer
}

// Subscribe follows one debate (or all of them with uuid.Nil). Call the returned
// function to stop; the channel is then closed.
func (h *Hub) Subscribe(debate uuid.UUID) (<-chan Change, func()) {
	s := &subscriber{debate: debate, ch: make(chan Change, 16)}
	h.mu.Lock()
	if h.subs == nil {
		h.subs = map[*subscriber]struct{}{}
	}
	h.subs[s] = struct{}{}
	h.mu.Unlock()
	return s.ch, func() {
		h.mu.Lock()
		if _, ok := h.subs[s]; ok {
			delete(h.subs, s)
			close(s.ch)
		}
		h.mu.Unlock()
	}
}

// Stats reports how many streams are open and how many distinct debates they follow.
func (h *Hub) Stats() (subscribers, debates int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	seen := map[uuid.UUID]bool{}
	for s := range h.subs {
		seen[s.debate] = true
	}
	return len(h.subs), len(seen)
}

// Run listens until ctx ends, reconnecting with backoff when the connection drops.
func (h *Hub) Run(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		err := h.listen(ctx)
		if ctx.Err() != nil {
			return
		}
		h.Log.Warn("live updates: listener stopped, reconnecting", "err", err, "in", backoff.String())
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (h *Hub) listen(ctx context.Context) error {
	conn, err := pgx.Connect(ctx, h.URL)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	if _, err := conn.Exec(ctx, "LISTEN "+Channel); err != nil {
		return err
	}
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		var c struct {
			Debate uuid.UUID `json:"debate"`
			What   string    `json:"what"`
		}
		if json.Unmarshal([]byte(n.Payload), &c) == nil && c.Debate != uuid.Nil {
			h.add(c.Debate, c.What)
		}
	}
}

// add records a change and schedules a coalesced delivery.
func (h *Hub) add(debate uuid.UUID, what string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pending == nil {
		h.pending = map[uuid.UUID]map[string]bool{}
	}
	if h.pending[debate] == nil {
		h.pending[debate] = map[string]bool{}
	}
	h.pending[debate][what] = true
	if h.timer == nil {
		d := h.Coalesce
		if d <= 0 {
			d = 300 * time.Millisecond
		}
		h.timer = time.AfterFunc(d, h.flush)
	}
}

func (h *Hub) flush() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.timer = nil
	for debate, set := range h.pending {
		c := Change{Debate: debate}
		for w := range set {
			c.What = append(c.What, w)
		}
		sort.Strings(c.What)
		for s := range h.subs {
			if s.debate != uuid.Nil && s.debate != debate {
				continue
			}
			select {
			case s.ch <- c:
			default: // a slow reader misses an intermediate change; the next one triggers a refresh anyway
			}
		}
	}
	h.pending = nil
}

// Publish injects a change without the database (tests, or same-process writers).
func (h *Hub) Publish(debate uuid.UUID, what string) { h.add(debate, what) }
