package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/AK11105/sidecar/internal/core"
)

// runRequest is the body of POST /sidecar/run.
type runRequest struct {
	Model    string          `json:"model"`
	Prompt   string          `json:"prompt"`
	System   string          `json:"system"`
	Schema   json.RawMessage `json:"schema"`
	Retries  *int            `json:"retries"`
	Session  string          `json:"session"`
	UseCache bool            `json:"use_cache"`
}

// handleRun is the one-call endpoint: a prompt in, the answer out. With a
// schema (in the request or the preset), the body is the validated JSON
// value itself, with no wrapper. Without one, it is {"text": "..."}.
func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var body runRequest
	if err := decodeBody(r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if body.Prompt == "" {
		writeErr(w, r, core.Errorf(http.StatusBadRequest, "invalid_request_error", "prompt is required"))
		return
	}
	retries := -1
	if body.Retries != nil {
		retries = *body.Retries
	}
	req := &core.Request{System: body.System, Messages: []core.Message{core.TextMessage("user", body.Prompt)}, Schema: body.Schema}
	c := &call{endpoint: "run", model: body.Model, req: req, retries: retries, session: body.Session, useCache: body.UseCache}
	headerOptions(r, c)
	o, err := s.run(r.Context(), c)
	s.log("run", start, o, status(err), err)
	setSidecarHeaders(w, o)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if o.json != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(append(o.json, '\n'))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"text": o.result.Text})
}
