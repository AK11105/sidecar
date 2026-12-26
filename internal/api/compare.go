package api

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/AK11105/sidecar/internal/core"
)

// compareRequest is the body of POST /sidecar/compare.
type compareRequest struct {
	Models   []string        `json:"models"`
	Prompt   string          `json:"prompt"`
	Messages []rawMessage    `json:"messages"`
	System   string          `json:"system"`
	Schema   json.RawMessage `json:"schema"`
	Retries  *int            `json:"retries"`
	UseCache bool            `json:"use_cache"`
}

type compareResult struct {
	Model    string          `json:"model"`
	Adapter  string          `json:"adapter,omitempty"`
	Text     string          `json:"text,omitempty"`
	JSON     json.RawMessage `json:"json,omitempty"`
	Usage    *core.Usage     `json:"usage,omitempty"`
	Attempts int             `json:"attempts,omitempty"`
	Cache    string          `json:"cache,omitempty"`
	Millis   int64           `json:"ms"`
	Error    *errorBody      `json:"error,omitempty"`
}

type errorBody struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// MaxCompare is the most models one compare request may name.
const MaxCompare = 4

// handleCompare sends one prompt to several models at once and returns
// every answer side by side, failures included.
func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var body compareRequest
	if err := decodeBody(r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	if len(body.Models) < 2 || len(body.Models) > MaxCompare {
		writeErr(w, r, core.Errorf(http.StatusBadRequest, "invalid_request_error", "models must list 2 to %d models", MaxCompare))
		return
	}
	var msgs []core.Message
	if body.Prompt != "" {
		msgs = append(msgs, core.TextMessage("user", body.Prompt))
	}
	for _, m := range body.Messages {
		blocks, err := parseContent(m.Content)
		if err != nil {
			writeErr(w, r, err)
			return
		}
		if m.Role != "user" && m.Role != "assistant" {
			writeErr(w, r, core.Errorf(http.StatusBadRequest, "invalid_request_error", "role must be user or assistant, not %q", m.Role))
			return
		}
		msgs = append(msgs, core.Message{Role: m.Role, Content: blocks})
	}
	if len(msgs) == 0 {
		writeErr(w, r, core.Errorf(http.StatusBadRequest, "invalid_request_error", "give a prompt or messages"))
		return
	}
	retries := -1
	if body.Retries != nil {
		retries = *body.Retries
	}

	results := make([]compareResult, len(body.Models))
	var wg sync.WaitGroup
	for i, model := range body.Models {
		wg.Add(1)
		go func(i int, model string) {
			defer wg.Done()
			t0 := time.Now()
			req := &core.Request{System: body.System, Messages: append([]core.Message(nil), msgs...), Schema: body.Schema}
			c := &call{endpoint: "compare", model: model, req: req, retries: retries, useCache: body.UseCache}
			o, err := s.run(r.Context(), c)
			s.log("compare", t0, o, status(err), err)
			res := compareResult{Model: model, Millis: time.Since(t0).Milliseconds()}
			if o != nil {
				res.Adapter, res.Cache = o.adapter, o.cache
			}
			if err != nil {
				e := core.AsError(err)
				res.Error = &errorBody{Type: e.Type, Message: e.Message}
			} else {
				res.Text, res.JSON, res.Attempts = o.result.Text, o.json, o.attempts
				u := o.result.Usage
				res.Usage = &u
			}
			results[i] = res
		}(i, model)
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, map[string]any{"results": results, "ms": time.Since(start).Milliseconds()})
}
