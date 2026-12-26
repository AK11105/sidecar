package openaicompat

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AK11105/sidecar/internal/core"
)

func TestRunAndStream(t *testing.T) {
	var lastBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("auth header = %q", r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/v1/models":
			io.WriteString(w, `{"data":[{"id":"models/gemini-x"},{"id":"llama"}]}`)
		case "/v1/chat/completions":
			json.NewDecoder(r.Body).Decode(&lastBody)
			if lastBody["stream"] == true {
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"He\"}}]}\n\n")
				io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"y\"},\"finish_reason\":\"stop\"}]}\n\n")
				io.WriteString(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":4,\"completion_tokens\":2}}\n\n")
				io.WriteString(w, "data: [DONE]\n\n")
				return
			}
			io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"{\"a\":1}"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1}}`)
		}
	}))
	defer srv.Close()
	a := New("local", srv.URL+"/v1", "k", nil)

	ms, err := a.Models(context.Background())
	if err != nil || len(ms) != 2 || ms[0].ID != "local/gemini-x" {
		t.Fatalf("models = %v, %v", ms, err)
	}

	res, err := a.Run(context.Background(), &core.Request{Model: "llama", System: "s",
		Messages: []core.Message{core.TextMessage("user", "hi")}, Schema: json.RawMessage(`{"type":"object"}`)}, nil)
	if err != nil || res.Text != `{"a":1}` || res.Usage.InputTokens != 3 {
		t.Fatalf("run = %+v, %v", res, err)
	}
	rf, _ := lastBody["response_format"].(map[string]any)
	if rf["type"] != "json_schema" {
		t.Errorf("response_format = %v", lastBody["response_format"])
	}
	msgs := lastBody["messages"].([]any)
	if msgs[0].(map[string]any)["role"] != "system" {
		t.Errorf("first message should be the system prompt: %v", msgs)
	}

	var parts []string
	res, err = a.Run(context.Background(), &core.Request{Model: "llama",
		Messages: []core.Message{core.TextMessage("user", "hi")}}, func(s string) { parts = append(parts, s) })
	if err != nil || res.Text != "Hey" || strings.Join(parts, "|") != "He|y" || res.Usage.OutputTokens != 2 {
		t.Fatalf("stream = %+v %v %v", res, parts, err)
	}
}

func TestPromptSchemaFallback(t *testing.T) {
	a := New("x", "http://unused/v1", "", nil)
	a.NativeSchema = false
	b := a.Body(&core.Request{Messages: []core.Message{core.TextMessage("user", "hi")}, Schema: json.RawMessage(`{"type":"array"}`)}, false)
	if b.ResponseFormat != nil {
		t.Error("response_format sent with NativeSchema off")
	}
	if !strings.Contains(b.Messages[0].Content, `{"type":"array"}`) {
		t.Errorf("schema not in the system prompt: %q", b.Messages[0].Content)
	}
}

func TestRateLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(429)
	}))
	defer srv.Close()
	_, err := New("x", srv.URL, "", nil).Run(context.Background(), &core.Request{Messages: []core.Message{core.TextMessage("user", "hi")}}, nil)
	e, ok := err.(*core.Error)
	if !ok || e.Status != 429 || e.RetryAfter.Seconds() != 7 {
		t.Fatalf("got %#v", err)
	}
}

func TestUnreachableSaysWhatToDo(t *testing.T) {
	a := New("local", "http://127.0.0.1:1/v1", "", nil)
	_, err := a.Run(context.Background(), &core.Request{Messages: []core.Message{{Role: "user", Content: []core.Block{{Type: "text", Text: "hi"}}}}}, nil)
	if err == nil || !strings.Contains(err.Error(), "start it and try again") {
		t.Fatalf("got %v", err)
	}
}
