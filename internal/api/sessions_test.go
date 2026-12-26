package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AK11105/sidecar/internal/cache"
	"github.com/AK11105/sidecar/internal/core"
	"github.com/AK11105/sidecar/internal/router"
	"github.com/AK11105/sidecar/internal/session"
	"github.com/AK11105/sidecar/internal/testutil"
)

// resumer is a fake adapter that resumes its own sessions.
type resumer struct {
	testutil.Fake
	ids  []string
	sent [][]core.Message
}

func (r *resumer) CanResume() bool { return true }
func (r *resumer) RunResume(ctx context.Context, req *core.Request, id, workDir string, emit core.Emit) (*core.Result, string, error) {
	r.ids = append(r.ids, id)
	r.sent = append(r.sent, req.Messages)
	res, err := r.Run(ctx, req, emit)
	return res, "native-1", err
}

func newFullServer(t *testing.T, a core.Adapter) *httptest.Server {
	t.Helper()
	dir := t.TempDir()
	r := router.New(map[string]core.Adapter{a.Name(): a, "other": &testutil.Fake{NameValue: "other", Replies: []string{"o"}}}, nil, a.Name())
	srv := httptest.NewServer((&Server{Router: r, Token: token, Sessions: session.Open(dir), Cache: cache.Open(dir, 0)}).Handler())
	t.Cleanup(srv.Close)
	return srv
}

func TestSessionKeepsHistory(t *testing.T) {
	f := &testutil.Fake{NameValue: "fake", Replies: []string{"first answer", "second answer"}}
	srv := newFullServer(t, f)
	post(t, srv.URL+"/v1/messages", `{"model":"fake/m1","max_tokens":10,"messages":[{"role":"user","content":"one"}],"sidecar":{"session":"plan"}}`, anthropicAuth).Body.Close()
	resp := post(t, srv.URL+"/v1/messages", `{"model":"fake/m1","max_tokens":10,"messages":[{"role":"user","content":"two"}],"sidecar":{"session":"plan"}}`, anthropicAuth)
	if resp.Header.Get("x-sidecar-session") != "plan" {
		t.Errorf("session header %q", resp.Header.Get("x-sidecar-session"))
	}
	resp.Body.Close()
	second := f.Requests[1].Messages
	if len(second) != 3 || second[0].Text() != "one" || second[1].Text() != "first answer" || second[2].Text() != "two" {
		t.Fatalf("second request did not carry the history: %+v", second)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/sidecar/sessions/plan", nil)
	req.Header.Set("x-api-key", token)
	got, _ := http.DefaultClient.Do(req)
	v := readJSON(t, got)
	if len(v["history"].([]any)) != 4 {
		t.Errorf("saved history %v", v["history"])
	}

	// A session belongs to one adapter.
	resp = post(t, srv.URL+"/v1/messages", `{"model":"other/m1","max_tokens":10,"messages":[{"role":"user","content":"x"}],"sidecar":{"session":"plan"}}`, anthropicAuth)
	if resp.StatusCode != 409 {
		t.Errorf("switching adapter: status %d", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodDelete, srv.URL+"/sidecar/sessions/plan", nil)
	req.Header.Set("x-api-key", token)
	got, _ = http.DefaultClient.Do(req)
	if got.StatusCode != 204 {
		t.Errorf("delete: status %d", got.StatusCode)
	}
}

func TestSessionResumesNatively(t *testing.T) {
	r := &resumer{Fake: testutil.Fake{NameValue: "cc", Replies: []string{"a1", "a2"}}}
	srv := newFullServer(t, r)
	for _, msg := range []string{"one", "two"} {
		post(t, srv.URL+"/sidecar/run", `{"model":"cc/sonnet","prompt":"`+msg+`","session":"s1"}`, openaiAuth).Body.Close()
	}
	if len(r.ids) != 2 || r.ids[0] != "" || r.ids[1] != "native-1" {
		t.Fatalf("resume ids %v", r.ids)
	}
	if len(r.sent[1]) != 1 || r.sent[1][0].Text() != "two" {
		t.Errorf("resumed call resent history: %+v", r.sent[1])
	}
}

func TestCacheIsOptIn(t *testing.T) {
	f := &testutil.Fake{NameValue: "fake", Replies: []string{"fresh 1", "fresh 2", "fresh 3"}}
	srv := newFullServer(t, f)
	body := `{"model":"fake/m1","messages":[{"role":"user","content":"same"}]}`
	cached := `{"model":"fake/m1","messages":[{"role":"user","content":"same"}],"sidecar":{"use_cache":true}}`

	text := func(resp *http.Response) string {
		v := readJSON(t, resp)
		return v["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)["content"].(string)
	}
	// Without use_cache, every request reaches the backend.
	post(t, srv.URL+"/v1/chat/completions", body, openaiAuth).Body.Close()
	resp := post(t, srv.URL+"/v1/chat/completions", body, openaiAuth)
	if resp.Header.Get("x-sidecar-cache") != "" || text(resp) != "fresh 2" {
		t.Fatal("request without use_cache was cached")
	}
	// With it, the first is a miss and the repeat a hit.
	resp = post(t, srv.URL+"/v1/chat/completions", cached, openaiAuth)
	if resp.Header.Get("x-sidecar-cache") != "miss" || text(resp) != "fresh 3" {
		t.Fatal("first cached request should be a miss")
	}
	resp = post(t, srv.URL+"/v1/chat/completions", cached, openaiAuth)
	if resp.Header.Get("x-sidecar-cache") != "hit" || text(resp) != "fresh 3" {
		t.Fatal("repeat should be a cache hit")
	}
	if len(f.Requests) != 3 {
		t.Errorf("backend called %d times, want 3", len(f.Requests))
	}
	// The header works too, and a session is never cached.
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/sidecar/run", strings.NewReader(`{"model":"fake/m1","prompt":"p","session":"x"}`))
	req.Header.Set("x-api-key", token)
	req.Header.Set("x-sidecar-use-cache", "true")
	got, _ := http.DefaultClient.Do(req)
	if got.Header.Get("x-sidecar-cache") != "skipped" {
		t.Errorf("session request cache header %q", got.Header.Get("x-sidecar-cache"))
	}
}

func TestCachedSchemaAnswer(t *testing.T) {
	f := &testutil.Fake{NameValue: "fake", Replies: []string{`{"a":1}`}}
	srv := newFullServer(t, f)
	body := `{"model":"fake/m1","prompt":"x","schema":{"type":"object"},"use_cache":true}`
	post(t, srv.URL+"/sidecar/run", body, openaiAuth).Body.Close()
	resp := post(t, srv.URL+"/sidecar/run", body, openaiAuth)
	v := readJSON(t, resp)
	if resp.Header.Get("x-sidecar-cache") != "hit" || v["a"] != float64(1) {
		t.Fatalf("cached schema answer: %v %v", resp.Header.Get("x-sidecar-cache"), v)
	}
}
