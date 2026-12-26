package api

import (
	"net/http"
	"time"

	"github.com/AK11105/sidecar/internal/core"
)

type sessionSummary struct {
	Name    string    `json:"name"`
	Adapter string    `json:"adapter"`
	Model   string    `json:"model"`
	Turns   int       `json:"turns"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

func (s *Server) handleSessionList(w http.ResponseWriter, r *http.Request) {
	if s.Sessions == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []any{}})
		return
	}
	list, err := s.Sessions.List()
	if err != nil {
		writeErr(w, r, err)
		return
	}
	out := make([]sessionSummary, 0, len(list))
	for _, x := range list {
		out = append(out, sessionSummary{Name: x.Name, Adapter: x.Adapter, Model: x.Model, Turns: len(x.History), Created: x.Created, Updated: x.Updated})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (s *Server) handleSessionGet(w http.ResponseWriter, r *http.Request) {
	if s.Sessions == nil {
		writeErr(w, r, core.Errorf(http.StatusNotFound, "not_found_error", "sessions are not turned on"))
		return
	}
	sess, ok, err := s.Sessions.Load(r.PathValue("name"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if !ok {
		writeErr(w, r, core.Errorf(http.StatusNotFound, "not_found_error", "no session named %q", r.PathValue("name")))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name": sess.Name, "adapter": sess.Adapter, "model": sess.Model,
		"history": sess.History, "created": sess.Created, "updated": sess.Updated,
	})
}

func (s *Server) handleSessionDelete(w http.ResponseWriter, r *http.Request) {
	if s.Sessions == nil {
		writeErr(w, r, core.Errorf(http.StatusNotFound, "not_found_error", "sessions are not turned on"))
		return
	}
	name := r.PathValue("name")
	unlock := s.Sessions.Lock(name)
	defer unlock()
	ok, err := s.Sessions.Delete(name)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if !ok {
		writeErr(w, r, core.Errorf(http.StatusNotFound, "not_found_error", "no session named %q", name))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
