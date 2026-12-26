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

	"github.com/AK11105/sidecar/internal/cache"
	"github.com/AK11105/sidecar/internal/config"
	"github.com/AK11105/sidecar/internal/core"
	"github.com/AK11105/sidecar/internal/router"
	"github.com/AK11105/sidecar/internal/schema"
	"github.com/AK11105/sidecar/internal/session"
	"github.com/AK11105/sidecar/internal/usage"
)

// Version is set at build time.
var Version = "dev"

// Server holds what the handlers need.
type Server struct {
	Router *router.Router
	Token  string
	Usage  *usage.Log
	// Sessions keeps named conversations; nil turns sessions off.
	Sessions *session.Store
	// Cache saves answers for requests that set use_cache; nil turns it off.
	Cache *cache.Store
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
	mux.HandleFunc("POST /v1/responses", s.handleResponses)
	mux.HandleFunc("POST /sidecar/run", s.handleRun)
	mux.HandleFunc("POST /sidecar/compare", s.handleCompare)
	mux.HandleFunc("GET /sidecar/status", s.handleStatus)
	mux.HandleFunc("GET /sidecar/sessions", s.handleSessionList)
	mux.HandleFunc("GET /sidecar/sessions/{name}", s.handleSessionGet)
	mux.HandleFunc("DELETE /sidecar/sessions/{name}", s.handleSessionDelete)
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
	session  string // keep the conversation under this name
	useCache bool   // answer from, and save to, the cache
}

type outcome struct {
	adapter  string
	model    string
	result   *core.Result
	json     json.RawMessage // set when a schema was enforced
	attempts int
	cache    string // "hit", "miss", "skipped" or empty when not asked
	session  string
}

// run resolves the model and runs the call: from the cache when asked and
// possible, inside a session when one is named, and enforcing a schema when
// one is set.
func (s *Server) run(ctx context.Context, c *call) (*outcome, error) {
	t, err := s.Router.Resolve(c.model)
	if err != nil {
		return nil, err
	}
	t.Apply(c.req)
	o := &outcome{adapter: t.Adapter.Name(), model: c.model, attempts: 1, session: c.session}
	retries := c.retries
	if retries < 0 && t.Preset != nil {
		retries = t.Preset.Retries
	}

	if c.session != "" {
		if c.useCache {
			o.cache = "skipped" // a session's answers depend on its history
		}
		return o, s.runSession(ctx, c, t.Adapter, retries, o)
	}

	var key string
	if c.useCache && s.Cache != nil {
		key = cache.Key(t.Adapter.Name(), c.req)
		if e, ok := s.Cache.Get(key); ok {
			o.cache, o.attempts = "hit", 0
			o.result = &core.Result{Text: e.Text, StopReason: e.StopReason, Usage: e.Usage}
			o.json = e.JSON
			return o, nil
		}
		o.cache = "miss"
	}
	if err := s.execute(ctx, c, t.Adapter, retries, o); err != nil {
		return o, err
	}
	if key != "" {
		s.Cache.Put(key, &cache.Entry{Text: o.result.Text, JSON: o.json, StopReason: o.result.StopReason, Usage: o.result.Usage})
	}
	return o, nil
}

// execute runs the request once, or through the schema check when a schema is set.
func (s *Server) execute(ctx context.Context, c *call, a core.Adapter, retries int, o *outcome) error {
	if len(c.req.Schema) > 0 {
		res, err := schema.Enforce(ctx, a, c.req, retries)
		if err != nil {
			return err
		}
		o.result, o.json, o.attempts = res.Result, res.JSON, res.Attempts
		o.result.Text = string(res.JSON)
		return nil
	}
	res, err := a.Run(ctx, c.req, c.emit)
	if err != nil {
		return err
	}
	o.result = res
	return nil
}

// runSession runs the call inside a named session: the request's messages
// are the new turns, and the answer is added to the saved history.
func (s *Server) runSession(ctx context.Context, c *call, a core.Adapter, retries int, o *outcome) error {
	if s.Sessions == nil {
		return core.Errorf(http.StatusBadRequest, "invalid_request_error", "sessions are not turned on")
	}
	if !session.ValidName(c.session) {
		return core.Errorf(http.StatusBadRequest, "invalid_request_error",
			"session name %q must be 1 to 64 letters, digits, - or _", c.session)
	}
	unlock := s.Sessions.Lock(c.session)
	defer unlock()
	sess, ok, err := s.Sessions.Load(c.session)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if !ok {
		sess = &session.Session{Name: c.session, Adapter: a.Name(), Model: c.model, Created: now}
	} else if sess.Adapter != a.Name() {
		return core.Errorf(http.StatusConflict, "invalid_request_error",
			"session %q belongs to adapter %q; start a new session to use %q", c.session, sess.Adapter, a.Name())
	}
	work, err := s.Sessions.WorkDir(c.session)
	if err != nil {
		return err
	}
	newTurns := append([]core.Message(nil), c.req.Messages...)
	sa := &session.Adapter{Inner: a, Session: sess, WorkDir: work}
	if err := s.execute(ctx, c, sa, retries, o); err != nil {
		return err // the saved session stays as it was
	}
	sess.History = append(sess.History, newTurns...)
	sess.History = append(sess.History, core.TextMessage("assistant", o.result.Text))
	sess.Model = c.model
	sess.Updated = now
	return s.Sessions.Save(sess)
}

func (s *Server) log(endpoint string, start time.Time, o *outcome, status int, err error) {
	e := usage.Entry{Time: start.UTC(), Endpoint: endpoint, Millis: time.Since(start).Milliseconds(), Status: status}
	if o != nil {
		e.Adapter, e.Model, e.Attempts, e.Cache, e.Session = o.adapter, o.model, o.attempts, o.cache, o.session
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
	if o.cache != "" {
		w.Header().Set("x-sidecar-cache", o.cache)
	}
	if o.session != "" {
		w.Header().Set("x-sidecar-session", o.session)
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
	if strings.HasPrefix(r.URL.Path, "/v1/chat/") || strings.HasPrefix(r.URL.Path, "/v1/responses") {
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

// headerOptions lets clients that can't add body fields set Sidecar options
// with x-sidecar-session and x-sidecar-use-cache headers. Body fields win.
func headerOptions(r *http.Request, c *call) {
	if c.session == "" {
		c.session = strings.TrimSpace(r.Header.Get("x-sidecar-session"))
	}
	if !c.useCache {
		v := strings.ToLower(strings.TrimSpace(r.Header.Get("x-sidecar-use-cache")))
		c.useCache = v == "true" || v == "1" || v == "yes"
	}
}
