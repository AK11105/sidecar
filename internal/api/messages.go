package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/AK11105/sidecar/internal/core"
)

// messagesRequest is the Claude Messages request body, plus Sidecar's own
// "sidecar" field.
type messagesRequest struct {
	Model         string          `json:"model"`
	MaxTokens     int             `json:"max_tokens"`
	System        json.RawMessage `json:"system"`
	Messages      []rawMessage    `json:"messages"`
	Stream        bool            `json:"stream"`
	Temperature   *float64        `json:"temperature"`
	TopP          *float64        `json:"top_p"`
	StopSequences []string        `json:"stop_sequences"`
	OutputFormat  *struct {
		Type   string          `json:"type"`
		Schema json.RawMessage `json:"schema"`
	} `json:"output_format"`
	Sidecar *sidecarOptions `json:"sidecar"`
}

// sidecarOptions are Sidecar's additions to a request.
type sidecarOptions struct {
	Schema   json.RawMessage `json:"schema"`
	Retries  *int            `json:"retries"`
	Session  string          `json:"session"`
	UseCache bool            `json:"use_cache"`
}

// apply copies the options onto a call.
func (o *sidecarOptions) apply(c *call) {
	if o == nil {
		return
	}
	if len(o.Schema) > 0 {
		c.req.Schema = o.Schema
	}
	if o.Retries != nil {
		c.retries = *o.Retries
	}
	c.session = o.Session
	c.useCache = o.UseCache
}

type rawMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

// parseContent reads content given as a string or as an array of blocks.
func parseContent(raw json.RawMessage) ([]core.Block, error) {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return []core.Block{{Type: "text", Text: s}}, nil
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil, core.Errorf(http.StatusBadRequest, "invalid_request_error", "content must be a string or a list of blocks")
	}
	out := make([]core.Block, 0, len(blocks))
	for _, b := range blocks {
		if b.Type != "text" {
			return nil, core.Errorf(http.StatusBadRequest, "invalid_request_error",
				"content blocks of type %q are not supported yet; Sidecar handles text for now", b.Type)
		}
		out = append(out, core.Block{Type: "text", Text: b.Text})
	}
	return out, nil
}

func parseSystem(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	blocks, err := parseContent(raw)
	if err != nil {
		return "", err
	}
	return core.Message{Content: blocks}.Text(), nil
}

func (s *Server) handleMessages(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var body messagesRequest
	if err := decodeBody(r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	req := &core.Request{MaxTokens: body.MaxTokens, Temperature: body.Temperature, TopP: body.TopP, Stop: body.StopSequences}
	var err error
	if req.System, err = parseSystem(body.System); err != nil {
		writeErr(w, r, err)
		return
	}
	for _, m := range body.Messages {
		if m.Role != "user" && m.Role != "assistant" {
			writeErr(w, r, core.Errorf(http.StatusBadRequest, "invalid_request_error", "role must be user or assistant, not %q", m.Role))
			return
		}
		blocks, err := parseContent(m.Content)
		if err != nil {
			writeErr(w, r, err)
			return
		}
		req.Messages = append(req.Messages, core.Message{Role: m.Role, Content: blocks})
	}
	if len(req.Messages) == 0 {
		writeErr(w, r, core.Errorf(http.StatusBadRequest, "invalid_request_error", "messages is empty"))
		return
	}
	if body.OutputFormat != nil && len(body.OutputFormat.Schema) > 0 {
		req.Schema = body.OutputFormat.Schema
	}
	c := &call{endpoint: "messages", model: body.Model, req: req, retries: -1}
	body.Sidecar.apply(c)
	headerOptions(r, c)
	id := newID("msg_")
	var stream *sse
	startStream := func() {
		if stream != nil {
			return
		}
		stream = startSSE(w)
		stream.event("message_start", map[string]any{"type": "message_start", "message": map[string]any{
			"id": id, "type": "message", "role": "assistant", "model": body.Model, "content": []any{},
			"stop_reason": nil, "stop_sequence": nil, "usage": map[string]int{"input_tokens": 0, "output_tokens": 0},
		}})
		stream.event("content_block_start", map[string]any{"type": "content_block_start", "index": 0,
			"content_block": map[string]any{"type": "text", "text": ""}})
	}
	delta := func(text string) {
		stream.event("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0,
			"delta": map[string]any{"type": "text_delta", "text": text}})
	}
	if body.Stream {
		c.emit = func(text string) {
			if stream == nil {
				setSidecarHeaders(w, &outcome{model: body.Model})
				startStream()
			}
			delta(text)
		}
	}

	o, err := s.run(r.Context(), c)
	s.log(c.endpoint, start, o, status(err), err)
	if err != nil {
		if stream != nil {
			e := core.AsError(err)
			stream.event("error", map[string]any{"type": "error", "error": map[string]any{"type": e.Type, "message": e.Message}})
			return
		}
		writeErr(w, r, err)
		return
	}
	res := o.result
	if body.Stream {
		if stream == nil {
			setSidecarHeaders(w, o)
			startStream()
			if res.Text != "" {
				delta(res.Text)
			}
		}
		stream.event("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
		stream.event("message_delta", map[string]any{"type": "message_delta",
			"delta": map[string]any{"stop_reason": res.StopReason, "stop_sequence": nil},
			"usage": map[string]int{"input_tokens": res.Usage.InputTokens, "output_tokens": res.Usage.OutputTokens}})
		stream.event("message_stop", map[string]any{"type": "message_stop"})
		return
	}
	setSidecarHeaders(w, o)
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id, "type": "message", "role": "assistant", "model": body.Model,
		"content":     []map[string]any{{"type": "text", "text": res.Text}},
		"stop_reason": res.StopReason, "stop_sequence": nil,
		"usage": map[string]int{"input_tokens": res.Usage.InputTokens, "output_tokens": res.Usage.OutputTokens},
	})
}

// joinNonEmpty joins the non-empty strings with blank lines.
func joinNonEmpty(parts ...string) string {
	var keep []string
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, "\n\n")
}
