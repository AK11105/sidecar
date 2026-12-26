package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/AK11105/sidecar/internal/core"
)

// responsesRequest is the subset of OpenAI's Responses API that Sidecar
// takes: text input, instructions, structured output and streaming.
type responsesRequest struct {
	Model           string          `json:"model"`
	Input           json.RawMessage `json:"input"`
	Instructions    string          `json:"instructions"`
	Stream          bool            `json:"stream"`
	MaxOutputTokens int             `json:"max_output_tokens"`
	Temperature     *float64        `json:"temperature"`
	TopP            *float64        `json:"top_p"`
	Text            *struct {
		Format *struct {
			Type   string          `json:"type"`
			Schema json.RawMessage `json:"schema"`
		} `json:"format"`
	} `json:"text"`
	Sidecar *sidecarOptions `json:"sidecar"`
}

// parseResponsesInput reads input given as a string or as a list of
// messages whose content is a string or input_text parts.
func parseResponsesInput(raw json.RawMessage) (system string, msgs []core.Message, err error) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return "", []core.Message{core.TextMessage("user", s)}, nil
	}
	var items []struct {
		Type    string          `json:"type"`
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return "", nil, core.Errorf(http.StatusBadRequest, "invalid_request_error", "input must be a string or a list of messages")
	}
	for _, it := range items {
		if it.Type != "" && it.Type != "message" {
			return "", nil, core.Errorf(http.StatusBadRequest, "invalid_request_error", "input items of type %q are not supported", it.Type)
		}
		var text string
		if json.Unmarshal(it.Content, &text) != nil {
			var parts []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			}
			if err := json.Unmarshal(it.Content, &parts); err != nil {
				return "", nil, core.Errorf(http.StatusBadRequest, "invalid_request_error", "content must be a string or a list of parts")
			}
			for _, p := range parts {
				if p.Type != "input_text" && p.Type != "output_text" && p.Type != "text" {
					return "", nil, core.Errorf(http.StatusBadRequest, "invalid_request_error", "content parts of type %q are not supported yet", p.Type)
				}
				text = joinNonEmpty(text, p.Text)
			}
		}
		switch it.Role {
		case "system", "developer":
			system = joinNonEmpty(system, text)
		case "user", "assistant":
			msgs = append(msgs, core.TextMessage(it.Role, text))
		default:
			return "", nil, core.Errorf(http.StatusBadRequest, "invalid_request_error", "role %q is not supported", it.Role)
		}
	}
	return system, msgs, nil
}

func (s *Server) handleResponses(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var body responsesRequest
	if err := decodeBody(r, &body); err != nil {
		writeErr(w, r, err)
		return
	}
	system, msgs, err := parseResponsesInput(body.Input)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if len(msgs) == 0 {
		writeErr(w, r, core.Errorf(http.StatusBadRequest, "invalid_request_error", "input has no user message"))
		return
	}
	req := &core.Request{System: joinNonEmpty(body.Instructions, system), Messages: msgs,
		MaxTokens: body.MaxOutputTokens, Temperature: body.Temperature, TopP: body.TopP}
	if body.Text != nil && body.Text.Format != nil {
		switch body.Text.Format.Type {
		case "json_schema":
			req.Schema = body.Text.Format.Schema
		case "json_object":
			req.Schema = json.RawMessage(`{"type":"object"}`)
		}
	}
	c := &call{endpoint: "responses", model: body.Model, req: req, retries: -1}
	body.Sidecar.apply(c)
	headerOptions(r, c)

	id, msgID := newID("resp_"), newID("msg_")
	created := time.Now().Unix()
	seq := 0
	var stream *sse
	send := func(typ string, v map[string]any) {
		v["type"] = typ
		v["sequence_number"] = seq
		seq++
		stream.event(typ, v)
	}
	envelope := func(status string, text string, u *core.Usage) map[string]any {
		out := []any{}
		if status == "completed" {
			out = append(out, messageItem(msgID, text, "completed"))
		}
		resp := map[string]any{"id": id, "object": "response", "created_at": created, "status": status,
			"model": body.Model, "output": out, "error": nil, "incomplete_details": nil,
			"instructions": nilIfEmpty(body.Instructions), "parallel_tool_calls": false, "tools": []any{}, "tool_choice": "none"}
		if u != nil {
			resp["usage"] = map[string]any{"input_tokens": u.InputTokens, "output_tokens": u.OutputTokens,
				"total_tokens":          u.InputTokens + u.OutputTokens,
				"input_tokens_details":  map[string]int{"cached_tokens": 0},
				"output_tokens_details": map[string]int{"reasoning_tokens": 0}}
		}
		return resp
	}
	startStream := func() {
		if stream != nil {
			return
		}
		stream = startSSE(w)
		send("response.created", map[string]any{"response": envelope("in_progress", "", nil)})
		send("response.output_item.added", map[string]any{"output_index": 0, "item": messageItem(msgID, "", "in_progress")})
		send("response.content_part.added", map[string]any{"item_id": msgID, "output_index": 0, "content_index": 0,
			"part": map[string]any{"type": "output_text", "text": "", "annotations": []any{}}})
	}
	delta := func(text string) {
		send("response.output_text.delta", map[string]any{"item_id": msgID, "output_index": 0, "content_index": 0, "delta": text})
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
			send("error", map[string]any{"code": e.Type, "message": e.Message, "param": nil})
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
		send("response.output_text.done", map[string]any{"item_id": msgID, "output_index": 0, "content_index": 0, "text": res.Text})
		send("response.content_part.done", map[string]any{"item_id": msgID, "output_index": 0, "content_index": 0,
			"part": map[string]any{"type": "output_text", "text": res.Text, "annotations": []any{}}})
		send("response.output_item.done", map[string]any{"output_index": 0, "item": messageItem(msgID, res.Text, "completed")})
		send("response.completed", map[string]any{"response": envelope("completed", res.Text, &res.Usage)})
		return
	}
	setSidecarHeaders(w, o)
	full := envelope("completed", res.Text, &res.Usage)
	full["output_text"] = res.Text
	writeJSON(w, http.StatusOK, full)
}

func messageItem(id, text, status string) map[string]any {
	content := []any{}
	if status == "completed" {
		content = append(content, map[string]any{"type": "output_text", "text": text, "annotations": []any{}})
	}
	return map[string]any{"type": "message", "id": id, "status": status, "role": "assistant", "content": content}
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
