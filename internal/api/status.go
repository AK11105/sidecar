package api

import (
	"net/http"
	"time"
)

// started is when the server process started.
var started = time.Now()

// cooler is implemented by adapters wrapped with a cooldown.
type cooler interface{ CoolingUntil() time.Time }

// handleStatus reports the adapters, their cooldowns, presets and sessions.
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	type adapterStatus struct {
		Name         string     `json:"name"`
		Harness      string     `json:"harness"`
		CoolingUntil *time.Time `json:"cooling_until,omitempty"`
	}
	adapters := []adapterStatus{}
	rt := s.rt()
	for _, n := range rt.Adapters() {
		a := rt.Adapter(n)
		st := adapterStatus{Name: n, Harness: a.Harness()}
		if c, ok := a.(cooler); ok {
			if t := c.CoolingUntil(); !t.IsZero() {
				st.CoolingUntil = &t
			}
		}
		adapters = append(adapters, st)
	}
	sessions := 0
	if s.Sessions != nil {
		if list, err := s.Sessions.List(); err == nil {
			sessions = len(list)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":  Version,
		"uptime_s": int(time.Since(started).Seconds()),
		"adapters": adapters,
		"presets":  rt.Presets(),
		"sessions": sessions,
		"cache":    s.Cache != nil,
	})
}
