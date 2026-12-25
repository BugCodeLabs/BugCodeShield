package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const Channel = "bugcodeshield:agent-events"

type Event struct {
	JobID   string         `json:"job_id"`
	Type    string         `json:"type"`
	State   string         `json:"state,omitempty"`
	Level   string         `json:"level,omitempty"`
	Message string         `json:"message"`
	Payload map[string]any `json:"payload,omitempty"`
	TS      string         `json:"ts,omitempty"`
}

type Hub struct {
	rdb  *redis.Client
	svc  *Service
	mu   sync.Mutex
	subs map[string]map[chan Event]struct{}
}

func NewHub(rdb *redis.Client, svc *Service) *Hub {
	return &Hub{rdb: rdb, svc: svc, subs: map[string]map[chan Event]struct{}{}}
}

func (h *Hub) Watch(jobID string) (<-chan Event, func()) {
	ch := make(chan Event, 64)
	h.mu.Lock()
	if h.subs[jobID] == nil {
		h.subs[jobID] = map[chan Event]struct{}{}
	}
	h.subs[jobID][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[jobID], ch)
		if len(h.subs[jobID]) == 0 {
			delete(h.subs, jobID)
		}
		h.mu.Unlock()
		// ch is not closed: dispatch may still hold it, and sending on a closed
		// channel would crash the API.
	}
}

func (h *Hub) Serve(ctx context.Context) {
	if h == nil || h.rdb == nil {
		return
	}
	for ctx.Err() == nil {
		if err := h.consume(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("agent event subscribe retrying", "error", err)
			time.Sleep(2 * time.Second)
		}
	}
}

func (h *Hub) consume(ctx context.Context) error {
	sub := h.rdb.Subscribe(ctx, Channel)
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil {
		return err
	}
	ch := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case msg, ok := <-ch:
			if !ok {
				return fmt.Errorf("redis subscription closed")
			}
			var ev Event
			if err := json.Unmarshal([]byte(msg.Payload), &ev); err != nil || ev.JobID == "" {
				continue
			}
			if h.svc != nil {
				h.svc.ingestEvent(ctx, ev)
			}
			h.dispatch(ev)
		}
	}
}

func (h *Hub) dispatch(ev Event) {
	h.mu.Lock()
	clients := make([]chan Event, 0, len(h.subs[ev.JobID]))
	for ch := range h.subs[ev.JobID] {
		clients = append(clients, ch)
	}
	h.mu.Unlock()
	for _, ch := range clients {
		select {
		case ch <- ev:
		default:
		}
	}
}
