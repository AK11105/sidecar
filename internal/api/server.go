// Package api serves Sidecar's HTTP endpoints: Claude Messages (the main
// format), OpenAI Chat Completions, a combined models list, and Sidecar's
// own one-call JSON endpoint.
package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/AK11105/sidecar/internal/config"
	"github.com/AK11105/sidecar/internal/core"
	"github.com/AK11105/sidecar/internal/router"
	"github.com/AK11105/sidecar/internal/schema"
	"github.com/AK11105/sidecar/internal/usage"
)

// Version is set at build time.
var Version = "dev"

// Server holds what the handlers need.
type Server struct {
	Router *router.Router
	Token  string
	Usage  *usage.Log
	// AllowAnyHost turns off the Host check, for when Sidecar is bound to
	// another address on purpose.
	AllowAnyHost bool
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/messages", s.handleMessages)
	mux.HandleFunc("POST /v1/chat/completions", s.handleChat)
	mux.HandleFunc("GET /v1/models", s.handleModels)
	mux.HandleFunc("POST /sidecar/run", s.handleRun)
	mux.HandleFunc("GET /sidecar/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": Version})
	})
	return s.guard(mux)
}

// guard checks the Host header (against DNS rebinding) and the token.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.AllowAnyHost && !localHost(r.Host) {
			http.Error(w, "Sidecar only answers requests to localhost", http.StatusForbidden)
			return
		}
		if r.Header.Get("Origin") != "" {
			// Browsers send Origin on cross-site requests; Sidecar serves programs, not web pages.
			http.Error(w, "requests from web pages are not allowed", http.StatusForbidden)
			return
		}
		got := r.Header.Get("x-api-key")
		if got == "" {
			got = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		if !config.TokenMatches(strings.TrimSpace(got), s.Token) {
			writeErr(w, r, core.Errorf(http.StatusUnauthorized, "authentication_error",
				"missing or wrong Sidecar token; run `sidecar token` to see it"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func localHost(hostport string) bool {
	h := hostport
	if host, _, err := net.SplitHostPort(hostport); err == nil {
		h = host
	}
	h = strings.Trim(h, "[]")
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// call is one request on its way to an adapter.
type call struct {
	endpoint string
	model    string
	req      *core.Request
	retries  int // -1: default
	emit     core.Emit
}

type outcome struct {
	adapter  string
	model    string
	result   *core.Result
	json     json.RawMessage // set when a schema was enforced
	attempts int
}

// run resolves the model and runs the call, enforcing a schema when one is set.
func (s *Server) run(ctx context.Context, c *call) (*outcome, error) {
	t, err := s.Router.Resolve(c.model)
	if err != nil {
		return nil, err
	}
	t.Apply(c.req)
	o := &outcome{adapter: t.Adapter.Name(), model: c.model, attempts: 1}
	if len(c.req.Schema) > 0 {
		retries := c.retries
		if retries < 0 && t.Preset != nil {
			retries = t.Preset.Retries
		}
		res, err := schema.Enforce(ctx, t.Adapter, c.req, retries)
		if err != nil {
			return o, err
		}
		o.result, o.json, o.attempts = res.Result, res.JSON, res.Attempts
		o.result.Text = string(res.JSON)
		return o, nil
	}
	res, err := t.Adapter.Run(ctx, c.req, c.emit)
	if err != nil {
		return o, err
	}
	o.result = res
	return o, nil
}

func (s *Server) log(endpoint string, start time.Time, o *outcome, status int, err error) {
	e := usage.Entry{Time: start.UTC(), Endpoint: endpoint, Millis: time.Since(start).Milliseconds(), Status: status}
	if o != nil {
		e.Adapter, e.Model, e.Attempts = o.adapter, o.model, o.attempts
		if o.result != nil {
			e.InputTokens, e.OutputTokens = o.result.Usage.InputTokens, o.result.Usage.OutputTokens
		}
	}
	if err != nil {
		e.Error = err.Error()
	}
	s.Usage.Add(e)
}

func setSidecarHeaders(w http.ResponseWriter, o *outcome) {
	if o == nil {
		return
	}
	w.Header().Set("x-sidecar-adapter", o.adapter)
	w.Header().Set("x-sidecar-model", o.model)
	if o.attempts > 0 {
		w.Header().Set("x-sidecar-attempts", strconv.Itoa(o.attempts))
	}
	if o.result != nil && len(o.result.Ignored) > 0 {
		w.Header().Set("x-sidecar-ignored", strings.Join(o.result.Ignored, ","))
	}
}

func newID(prefix string) string {
	b := make([]byte, 12)
	rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// writeErr writes an error in the shape the endpoint's callers expect.
func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	e := core.AsError(err)
	if errors.Is(err, context.Canceled) {
		return
	}
	if e.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(e.RetryAfter.Seconds()+0.999)))
	}
	if strings.HasPrefix(r.URL.Path, "/v1/chat/") {
		writeJSON(w, e.Status, map[string]any{"error": map[string]any{"message": e.Message, "type": e.Type, "code": e.Type}})
		return
	}
	writeJSON(w, e.Status, map[string]any{"type": "error", "error": map[string]any{"type": e.Type, "message": e.Message}})
}

func status(err error) int {
	if err == nil {
		return http.StatusOK
	}
	return core.AsError(err).Status
}

// decodeBody reads a JSON request body of at most 32 MB.
func decodeBody(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 32<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return core.Errorf(http.StatusBadRequest, "invalid_request_error", "request body is not valid JSON: %v", err)
	}
	return nil
}

// sse writes server-sent events.
type sse struct {
	w http.ResponseWriter
	f http.Flusher
}

func startSSE(w http.ResponseWriter) *sse {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	f, _ := w.(http.Flusher)
	return &sse{w: w, f: f}
}

func (s *sse) event(name string, v any) {
	b, _ := json.Marshal(v)
	if name != "" {
		s.w.Write([]byte("event: " + name + "\n"))
	}
	s.w.Write([]byte("data: "))
	s.w.Write(b)
	s.w.Write([]byte("\n\n"))
	if s.f != nil {
		s.f.Flush()
	}
}

func (s *sse) raw(data string) {
	s.w.Write([]byte("data: " + data + "\n\n"))
	if s.f != nil {
		s.f.Flush()
	}
}
