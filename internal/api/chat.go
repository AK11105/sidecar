package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/AK11105/sidecar/internal/core"
)

// chatRequest is the OpenAI Chat Completions request body, plus "sidecar".
type chatRequest struct {
	Model         string       `json:"model"`
	Messages      []rawMessage `json:"messages"`
	Stream        bool         `json:"stream"`
	StreamOptions *struct {
		IncludeUsage bool `json:"include_usage"`
	} `json:"stream_options"`
	MaxTokens           int             `json:"max_tokens"`
	MaxCompletionTokens int             `json:"max_completion_tokens"`
	Temperature         *float64        `json:"temperature"`
	TopP                *float64        `json:"top_p"`
	Stop                json.RawMessage `json:"stop"`
	ResponseFormat      *struct {
		Type       string `json:"type"`
		JSONSchema *struct {
			Schema json.RawMessage `json:"schema"`
		} `json:"json_schema"`
	} `json:"response_format"`
	Sidecar *sidecarOptions `json:"sidecar"`
}

func finishReason(stop string) string {
	if stop == "max_tokens" {
		return "length"
	}
	return "stop"
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var body chatRequest
	if err := decodeBody(r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	req := &core.Request{MaxTokens: body.MaxTokens, Temperature: body.Temperature, TopP: body.TopP}
	if body.MaxCompletionTokens > 0 {
		req.MaxTokens = body.MaxCompletionTokens
	}
	if len(body.Stop) > 0 {
		var one string
		if json.Unmarshal(body.Stop, &one) == nil {
			req.Stop = []string{one}
		} else {
			json.Unmarshal(body.Stop, &req.Stop)
		}
	}
	for _, m := range body.Messages {
		blocks, err := parseContent(m.Content)
		if err != nil {
			writeErr(w, r, err)
			return
		}
		msg := core.Message{Role: m.Role, Content: blocks}
		switch m.Role {
		case "system", "developer":
			req.System = joinNonEmpty(req.System, msg.Text())
		case "user", "assistant":
			req.Messages = append(req.Messages, msg)
		default:
			writeErr(w, r, core.Errorf(http.StatusBadRequest, "invalid_request_error", "role %q is not supported", m.Role))
			return
		}
	}
	if len(req.Messages) == 0 {
		writeErr(w, r, core.Errorf(http.StatusBadRequest, "invalid_request_error", "messages has no user message"))
		return
	}
	retries := -1
	if rf := body.ResponseFormat; rf != nil {
		switch rf.Type {
		case "json_schema":
			if rf.JSONSchema != nil {
				req.Schema = rf.JSONSchema.Schema
			}
		case "json_object":
			req.Schema = json.RawMessage(`{"type":"object"}`)
		}
	}
	if body.Sidecar != nil {
		if len(body.Sidecar.Schema) > 0 {
			req.Schema = body.Sidecar.Schema
		}
		if body.Sidecar.Retries != nil {
			retries = *body.Sidecar.Retries
		}
	}

	c := &call{endpoint: "chat", model: body.Model, req: req, retries: retries}
	id := newID("chatcmpl-")
	created := time.Now().Unix()
	var stream *sse
	chunk := func(delta map[string]any, finish any) map[string]any {
		return map[string]any{"id": id, "object": "chat.completion.chunk", "created": created, "model": body.Model,
			"choices": []map[string]any{{"index": 0, "delta": delta, "finish_reason": finish}}}
	}
	startStream := func() {
		if stream == nil {
			stream = startSSE(w)
			stream.event("", chunk(map[string]any{"role": "assistant", "content": ""}, nil))
		}
	}
	if body.Stream {
		c.emit = func(text string) {
			if stream == nil {
				setSidecarHeaders(w, &outcome{model: body.Model})
				startStream()
			}
			stream.event("", chunk(map[string]any{"content": text}, nil))
		}
	}

	o, err := s.run(r.Context(), c)
	s.log(c.endpoint, start, o, status(err), err)
	if err != nil {
		if stream != nil {
			e := core.AsError(err)
			stream.event("", map[string]any{"error": map[string]any{"message": e.Message, "type": e.Type}})
			stream.raw("[DONE]")
			return
		}
		writeErr(w, r, err)
		return
	}
	res := o.result
	u := map[string]int{"prompt_tokens": res.Usage.InputTokens, "completion_tokens": res.Usage.OutputTokens,
		"total_tokens": res.Usage.InputTokens + res.Usage.OutputTokens}
	if body.Stream {
		if stream == nil {
			setSidecarHeaders(w, o)
			startStream()
			if res.Text != "" {
				stream.event("", chunk(map[string]any{"content": res.Text}, nil))
			}
		}
		stream.event("", chunk(map[string]any{}, finishReason(res.StopReason)))
		if body.StreamOptions != nil && body.StreamOptions.IncludeUsage {
			stream.event("", map[string]any{"id": id, "object": "chat.completion.chunk", "created": created,
				"model": body.Model, "choices": []any{}, "usage": u})
		}
		stream.raw("[DONE]")
		return
	}
	setSidecarHeaders(w, o)
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id, "object": "chat.completion", "created": created, "model": body.Model,
		"choices": []map[string]any{{"index": 0, "finish_reason": finishReason(res.StopReason),
			"message": map[string]any{"role": "assistant", "content": res.Text}}},
		"usage": u,
	})
}
