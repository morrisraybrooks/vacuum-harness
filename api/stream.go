package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/core"
)

// The agent system had no window into it at all: cmd/server served JSON and
// nothing else, which is part of why a message bus that delivered to nobody
// went unnoticed for the whole life of the project. This is that window. It
// taps the real bus and streams every message to the browser as it happens.

// streamEvent is one line on the wire.
type streamEvent struct {
	At      string `json:"at"`
	Type    string `json:"type"`
	Sender  string `json:"sender"`
	Text    string `json:"text,omitempty"`
	Payload string `json:"payload,omitempty"`
}

// streamHub fans bus messages out to whoever has the page open.
type streamHub struct {
	mu      sync.Mutex
	clients map[chan streamEvent]struct{}
	recent  []streamEvent
}

func newStreamHub() *streamHub {
	return &streamHub{clients: make(map[chan streamEvent]struct{})}
}

// add registers a listener and returns it with the backlog, so a page opened
// mid-session is not staring at nothing.
func (h *streamHub) add() (chan streamEvent, []streamEvent) {
	ch := make(chan streamEvent, 256)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[ch] = struct{}{}
	backlog := append([]streamEvent(nil), h.recent...)
	return ch, backlog
}

func (h *streamHub) remove(ch chan streamEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[ch]; ok {
		delete(h.clients, ch)
		close(ch)
	}
}

// publish sends to every listener. A listener that is not keeping up is
// skipped rather than blocking the bus: this is a viewer, and it must never
// be able to wedge the agents it is watching.
func (h *streamHub) publish(ev streamEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.recent = append(h.recent, ev)
	if len(h.recent) > 200 {
		h.recent = h.recent[len(h.recent)-200:]
	}

	for ch := range h.clients {
		select {
		case ch <- ev:
		default:
		}
	}
}

// attachStream taps the message bus. It registers under an id of its own so
// the bus can reach it, and subscribes to everything.
func (s *Server) attachStream(bus *core.MessageBus) {
	if bus == nil || s.hub == nil {
		return
	}

	const viewerID = "api_stream_viewer"
	bus.RegisterAgentHandler(viewerID, func(msg *core.AgentMessage) {
		s.hub.publish(streamEvent{
			At:      time.Now().Format("15:04:05.000"),
			Type:    string(msg.Type),
			Sender:  msg.Sender,
			Text:    spokenText(msg),
			Payload: payloadSummary(msg),
		})
	})
	bus.SubscribeAll(viewerID)
}

// utteranceStarted is the moment the machine actually says a line.
//
// One spoken line produces three bus messages - utterance_queued,
// utterance_started and utterance_completed - and all three carry the same
// text. A viewer that renders every message with a text field shows the line
// three times, which is what the first version of this page did. Only the
// start is the saying of it.
const utteranceStarted core.MessageType = "utterance_started"

// spokenText pulls the words out of a dialogue message, so the page can show
// what the machine actually said rather than a type name. It is deliberately
// narrow: see utteranceStarted.
func spokenText(msg *core.AgentMessage) string {
	if msg.Type != utteranceStarted {
		return ""
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := msg.GetPayload(&body); err == nil && body.Text != "" {
		return body.Text
	}
	return ""
}

// payloadSummary renders the payload compactly for the detail line.
func payloadSummary(msg *core.AgentMessage) string {
	var raw map[string]any
	if err := msg.GetPayload(&raw); err != nil || len(raw) == 0 {
		return ""
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return ""
	}
	const max = 220
	if len(b) > max {
		return string(b[:max]) + "…"
	}
	return string(b)
}

// handleStream serves the live feed as server-sent events.
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONResponse(w, http.StatusInternalServerError,
			map[string]any{"error": "this server cannot stream"})
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	ch, backlog := s.hub.add()
	defer s.hub.remove(ch)

	send := func(ev streamEvent) bool {
		b, err := json.Marshal(ev)
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	for _, ev := range backlog {
		if !send(ev) {
			return
		}
	}
	// A first flush so the page knows it is connected even before any agent
	// says anything.
	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	keepalive := time.NewTicker(20 * time.Second)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev, open := <-ch:
			if !open {
				return
			}
			if !send(ev) {
				return
			}
		case <-keepalive.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// handleEmitEdge broadcasts an edge-detected event. In a running system the
// arousal analyst sends this; here it is the operator's button, so that the
// edge dialogue can be seen without hardware.
func (s *Server) handleEmitEdge(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	bus := s.messageBus
	s.mu.RUnlock()

	if bus == nil {
		writeJSONResponse(w, http.StatusServiceUnavailable,
			map[string]any{"error": "no message bus"})
		return
	}

	var req struct {
		EdgeNumber int     `json:"edgeNumber"`
		Intensity  float64 `json:"intensity"`
	}
	_ = decodeBody(w, r, &req)
	if req.EdgeNumber <= 0 {
		req.EdgeNumber = 1
	}
	if req.Intensity <= 0 {
		req.Intensity = 0.6
	}

	msg := core.NewAgentMessage(core.MessageEdgeDetected, "operator").
		WithPayload(map[string]any{
			"edgeNumber": req.EdgeNumber,
			"intensity":  req.Intensity,
		})
	if err := bus.Broadcast(msg); err != nil {
		writeJSONResponse(w, http.StatusInternalServerError,
			map[string]any{"error": err.Error()})
		return
	}

	writeJSONResponse(w, http.StatusOK, map[string]any{
		"emitted":    "edge_detected",
		"edgeNumber": req.EdgeNumber,
	})
}
