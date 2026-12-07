package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/mschultheis/ezdash/internal/engine"
)

// NotifyConfig sends the SSE event `config` to every connected client. Call it
// after a successful config reload.
func (s *Server) NotifyConfig() {
	s.cmu.Lock()
	defer s.cmu.Unlock()
	for _, ch := range s.cfgSubs {
		select {
		case ch <- struct{}{}:
		default: // a config event is already pending for this client
		}
	}
}

func (s *Server) subscribeConfig() (<-chan struct{}, func()) {
	s.cmu.Lock()
	defer s.cmu.Unlock()
	id := s.nextSub
	s.nextSub++
	ch := make(chan struct{}, 1)
	s.cfgSubs[id] = ch
	return ch, func() {
		s.cmu.Lock()
		defer s.cmu.Unlock()
		delete(s.cfgSubs, id)
	}
}

// handleStream streams tile states as SSE: all current states first, then
// every change, plus `config` events and a keep-alive comment.
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")

	// Subscribe before taking the snapshot so no change is missed.
	states, unsub := s.eng.Subscribe()
	defer unsub()
	cfgCh, unsubCfg := s.subscribeConfig()
	defer unsubCfg()

	w.WriteHeader(http.StatusOK)
	for _, st := range s.eng.Snapshot() {
		if !writeState(w, st) {
			return
		}
	}
	if rc.Flush() != nil {
		return
	}

	ping := time.NewTicker(s.ping)
	defer ping.Stop()
	for {
		var err error
		select {
		case <-r.Context().Done():
			return
		case st, ok := <-states:
			if !ok {
				return
			}
			if !writeState(w, st) {
				return
			}
		case <-cfgCh:
			_, err = fmt.Fprint(w, "event: config\ndata: {}\n\n")
		case <-ping.C:
			_, err = fmt.Fprint(w, ": ping\n\n")
		}
		if err != nil || rc.Flush() != nil {
			return
		}
	}
}

func writeState(w http.ResponseWriter, st engine.TileState) bool {
	b, err := json.Marshal(st)
	if err != nil {
		return true // skip an unencodable state rather than dropping the stream
	}
	_, err = fmt.Fprintf(w, "event: state\ndata: %s\n\n", b)
	return err == nil
}
