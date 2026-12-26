package api

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AK11105/sidecar/internal/core"
	"github.com/AK11105/sidecar/internal/router"
	"github.com/AK11105/sidecar/internal/testutil"
)

const token = "sc-test"

func newServer(t *testing.T, replies ...string) (*httptest.Server, *testutil.Fake) {
	t.Helper()
	f := &testutil.Fake{NameValue: "fake", Replies: replies}
	r := router.New(map[string]core.Adapter{"fake": f}, map[string]router.Preset{
		"todo": {Model: "fake/m1", System: "List tasks.", Schema: json.RawMessage(`{"type":"array","items":{"type":"string"}}`), Retries: -1},
	}, "fake")
	srv := httptest.NewServer((&Server{Router: r, Token: token}).Handler())
	t.Cleanup(srv.Close)
	return srv, f
}

func post(t *testing.T, url, body string, hdr map[string]string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

var anthropicAuth = map[string]string{"x-api-key": token}
var openaiAuth = map[string]string{"Authorization": "Bearer " + token}

func readJSON(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	defer resp.Body.Close()
	var v map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestAuthAndHost(t *testing.T) {
	srv, _ := newServer(t, "hi")
	resp := post(t, srv.URL+"/v1/messages", `{}`, nil)
	if resp.StatusCode != 401 {
		t.Errorf("no token: status %d", resp.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/models", nil)
	req.Host = "evil.example"
	req.Header.Set("x-api-key", token)
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != 403 {
		t.Errorf("foreign Host: status %d", resp.StatusCode)
	}
	req, _ = http.NewRequest(http.MethodGet, srv.URL+"/v1/models", nil)
	req.Header.Set("x-api-key", token)
	req.Header.Set("Origin", "https://evil.example")
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != 403 {
		t.Errorf("browser Origin: status %d", resp.StatusCode)
	}
}

func TestMessages(t *testing.T) {
	srv, f := newServer(t, "Hello there")
	resp := post(t, srv.URL+"/v1/messages", `{"model":"fake/m1","max_tokens":100,"system":[{"type":"text","text":"Be kind."}],
		"messages":[{"role":"user","content":"hi"},{"role":"assistant","content":[{"type":"text","text":"yo"}]},{"role":"user","content":"again"}]}`, anthropicAuth)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if resp.Header.Get("x-sidecar-adapter") != "fake" {
		t.Errorf("missing adapter header")
	}
	v := readJSON(t, resp)
	content := v["content"].([]any)[0].(map[string]any)
	if v["type"] != "message" || content["text"] != "Hello there" || v["stop_reason"] != "end_turn" {
		t.Fatalf("body %v", v)
	}
	got := f.Requests[0]
	if got.System != "Be kind." || len(got.Messages) != 3 || got.Model != "m1" || got.MaxTokens != 100 {
		t.Errorf("request reached adapter as %+v", got)
	}
}

func sseEvents(t *testing.T, resp *http.Response) []string {
	t.Helper()
	defer resp.Body.Close()
	var data []string
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if d, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
			data = append(data, d)
		}
	}
	return data
}

func TestMessagesStream(t *testing.T) {
	srv, _ := newServer(t, "Hello")
	resp := post(t, srv.URL+"/v1/messages", `{"model":"m1","max_tokens":10,"stream":true,"messages":[{"role":"user","content":"hi"}]}`, anthropicAuth)
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	events := sseEvents(t, resp)
	var types []string
	var text strings.Builder
	for _, e := range events {
		var v map[string]any
		json.Unmarshal([]byte(e), &v)
		types = append(types, v["type"].(string))
		if d, ok := v["delta"].(map[string]any); ok && d["type"] == "text_delta" {
			text.WriteString(d["text"].(string))
		}
	}
	want := "message_start,content_block_start,content_block_delta,content_block_delta,content_block_stop,message_delta,message_stop"
	if strings.Join(types, ",") != want || text.String() != "Hello" {
		t.Fatalf("events %v, text %q", types, text.String())
	}
}

func TestMessagesSchemaOverride(t *testing.T) {
	srv, f := newServer(t, "not json", `{"n":3}`)
	resp := post(t, srv.URL+"/v1/messages", `{"model":"fake/m1","max_tokens":10,"messages":[{"role":"user","content":"count"}],
		"sidecar":{"schema":{"type":"object","properties":{"n":{"type":"integer"}},"required":["n"]}}}`, anthropicAuth)
	v := readJSON(t, resp)
	if resp.Header.Get("x-sidecar-attempts") != "2" {
		t.Errorf("attempts header %q", resp.Header.Get("x-sidecar-attempts"))
	}
	if v["content"].([]any)[0].(map[string]any)["text"] != `{"n":3}` {
		t.Fatalf("body %v", v)
	}
	if len(f.Requests) != 2 {
		t.Errorf("%d attempts", len(f.Requests))
	}
}

func TestChat(t *testing.T) {
	srv, f := newServer(t, "Hi")
	resp := post(t, srv.URL+"/v1/chat/completions", `{"model":"fake/m1","messages":[{"role":"system","content":"S"},{"role":"user","content":[{"type":"text","text":"hello"}]}],"temperature":0.5}`, openaiAuth)
	v := readJSON(t, resp)
	msg := v["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)
	if v["object"] != "chat.completion" || msg["content"] != "Hi" {
		t.Fatalf("body %v", v)
	}
	if f.Requests[0].System != "S" || *f.Requests[0].Temperature != 0.5 {
		t.Errorf("request %+v", f.Requests[0])
	}
}

func TestChatStreamAndResponseFormat(t *testing.T) {
	srv, _ := newServer(t, "Hey")
	resp := post(t, srv.URL+"/v1/chat/completions", `{"model":"fake/m1","stream":true,"stream_options":{"include_usage":true},"messages":[{"role":"user","content":"x"}]}`, openaiAuth)
	events := sseEvents(t, resp)
	if events[len(events)-1] != "[DONE]" {
		t.Fatalf("no [DONE]: %v", events)
	}
	var text strings.Builder
	for _, e := range events[:len(events)-1] {
		var v struct {
			Choices []struct {
				Delta struct{ Content string } `json:"delta"`
			} `json:"choices"`
		}
		json.Unmarshal([]byte(e), &v)
		for _, c := range v.Choices {
			text.WriteString(c.Delta.Content)
		}
	}
	if text.String() != "Hey" {
		t.Errorf("streamed %q", text.String())
	}

	srv2, _ := newServer(t, `{"ok":true}`)
	resp = post(t, srv2.URL+"/v1/chat/completions", `{"model":"fake/m1","messages":[{"role":"user","content":"x"}],
		"response_format":{"type":"json_schema","json_schema":{"name":"r","schema":{"type":"object","required":["ok"]}}}}`, openaiAuth)
	v := readJSON(t, resp)
	if v["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)["content"] != `{"ok":true}` {
		t.Fatalf("body %v", v)
	}
}

func TestRunWithPreset(t *testing.T) {
	srv, f := newServer(t, "```json\n[\"a\", \"b\"]\n```")
	resp := post(t, srv.URL+"/sidecar/run", `{"model":"preset/todo","prompt":"plan my day"}`, openaiAuth)
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || strings.TrimSpace(string(b)) != `["a","b"]` {
		t.Fatalf("status %d body %s", resp.StatusCode, b)
	}
	if f.Requests[0].System != "List tasks." {
		t.Errorf("preset system prompt not applied: %q", f.Requests[0].System)
	}
}

func TestRunSchemaFailure(t *testing.T) {
	srv, _ := newServer(t, "never json")
	resp := post(t, srv.URL+"/sidecar/run", `{"model":"fake/m1","prompt":"x","schema":{"type":"object"},"retries":1}`, openaiAuth)
	v := readJSON(t, resp)
	if resp.StatusCode != 422 || v["error"].(map[string]any)["type"] != "schema_error" {
		t.Fatalf("status %d body %v", resp.StatusCode, v)
	}
}

func TestModelsAndUnknownModel(t *testing.T) {
	srv, _ := newServer(t, "x")
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/models", nil)
	req.Header.Set("x-api-key", token)
	resp, _ := http.DefaultClient.Do(req)
	v := readJSON(t, resp)
	data := v["data"].([]any)
	if len(data) != 2 || data[1].(map[string]any)["id"] != "preset/todo" {
		t.Fatalf("models %v", v)
	}
	resp = post(t, srv.URL+"/v1/chat/completions", `{"model":"preset/nope","messages":[{"role":"user","content":"x"}]}`, openaiAuth)
	if resp.StatusCode != 404 {
		t.Errorf("unknown preset: status %d", resp.StatusCode)
	}
}
