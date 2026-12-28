package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AK11105/sidecar/internal/core"
	"github.com/AK11105/sidecar/internal/router"
	"github.com/AK11105/sidecar/internal/testutil"
)

func TestCompare(t *testing.T) {
	f := &testutil.Fake{NameValue: "fake", Replies: []string{"answer"}}
	srv := newFullServer(t, f) // also has an adapter named other
	resp := post(t, srv.URL+"/sidecar/compare", `{"models":["fake/m1","other/m2","preset/nope"],"prompt":"hi"}`, openaiAuth)
	v := readJSON(t, resp)
	results := v["results"].([]any)
	if len(results) != 3 {
		t.Fatalf("results %v", v)
	}
	a, b, c := results[0].(map[string]any), results[1].(map[string]any), results[2].(map[string]any)
	if a["text"] != "answer" || b["text"] != "o" || c["error"] == nil {
		t.Errorf("results %v", results)
	}
	resp = post(t, srv.URL+"/sidecar/compare", `{"models":["fake/m1"],"prompt":"hi"}`, openaiAuth)
	if resp.StatusCode != 400 {
		t.Errorf("one model: status %d", resp.StatusCode)
	}
}

func TestResponses(t *testing.T) {
	srv, f := newServer(t, "Hello")
	resp := post(t, srv.URL+"/v1/responses", `{"model":"fake/m1","instructions":"Be brief.","input":[{"role":"user","content":[{"type":"input_text","text":"hi"}]}]}`, openaiAuth)
	v := readJSON(t, resp)
	if v["object"] != "response" || v["output_text"] != "Hello" || v["status"] != "completed" {
		t.Fatalf("body %v", v)
	}
	if f.Requests[0].System != "Be brief." {
		t.Errorf("instructions not passed: %q", f.Requests[0].System)
	}
	resp = post(t, srv.URL+"/v1/responses", `{"model":"fake/m1","input":"hi","stream":true}`, openaiAuth)
	events := sseEvents(t, resp)
	var types []string
	for _, e := range events {
		var m map[string]any
		json.Unmarshal([]byte(e), &m)
		types = append(types, m["type"].(string))
	}
	if types[0] != "response.created" || types[len(types)-1] != "response.completed" || !strings.Contains(strings.Join(types, ","), "response.output_text.delta") {
		t.Errorf("stream events %v", types)
	}
}

func TestStatus(t *testing.T) {
	srv := newFullServer(t, &testutil.Fake{NameValue: "fake", Replies: []string{"x"}})
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/sidecar/status", nil)
	req.Header.Set("x-api-key", token)
	resp, _ := http.DefaultClient.Do(req)
	v := readJSON(t, resp)
	if len(v["adapters"].([]any)) != 2 {
		t.Errorf("status %v", v)
	}
}

func TestAppAndOrigins(t *testing.T) {
	f := &testutil.Fake{NameValue: "fake"}
	r := router.New(map[string]core.Adapter{"fake": f}, nil, "fake")
	srv := &Server{Router: r, Token: token, App: http.FileServer(http.Dir(t.TempDir()))}
	hs := httptest.NewServer(srv.Handler())
	defer hs.Close()
	// The app's files load without the token.
	resp, err := http.Get(hs.URL + "/app/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("app: %d %v", resp.StatusCode, resp.Header)
	}
	check := func(origin string, want int) {
		t.Helper()
		req, _ := http.NewRequest("GET", hs.URL+"/sidecar/status", nil)
		req.Header.Set("x-api-key", token)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("origin %q: got %d, want %d", origin, resp.StatusCode, want)
		}
	}
	check("", 200)
	check(hs.URL, 200)                // the app itself
	check("http://evil.example", 403) // any other page
	check("http://127.0.0.1:1", 403)  // another local port
}
