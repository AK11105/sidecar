// Package openaicompat talks to any server that speaks OpenAI's Chat
// Completions API: Ollama, LM Studio, llama.cpp, vLLM, Gemini's
// OpenAI-compatible endpoint, OpenAI itself and many more. One generic
// adapter, so Sidecar needs no catalogue of providers.
package openaicompat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/AK11105/sidecar/internal/core"
	"github.com/AK11105/sidecar/internal/schema"
)

// Adapter calls one OpenAI-compatible server.
type Adapter struct {
	name    string
	baseURL string
	key     string
	// NativeSchema sends response_format json_schema. Turn it off for servers
	// that reject it; Sidecar then asks for JSON in the system prompt.
	NativeSchema bool
	client       *http.Client
}

// New returns an adapter for the server at baseURL (for example
// http://127.0.0.1:11434/v1). key may be empty.
func New(name, baseURL, key string, client *http.Client) *Adapter {
	if client == nil {
		client = &http.Client{Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     90 * time.Second,
			ForceAttemptHTTP2:   true,
		}}
	}
	return &Adapter{name: name, baseURL: strings.TrimRight(baseURL, "/"), key: key, NativeSchema: true, client: client}
}

func (a *Adapter) Name() string    { return a.name }
func (a *Adapter) Harness() string { return "raw" }

func (a *Adapter) newReq(ctx context.Context, method, path string, body any) (*http.Request, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	r, err := http.NewRequestWithContext(ctx, method, a.baseURL+path, rd)
	if err != nil {
		return nil, err
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if a.key != "" {
		r.Header.Set("Authorization", "Bearer "+a.key)
	}
	return r, nil
}

func (a *Adapter) Models(ctx context.Context) ([]core.ModelInfo, error) {
	r, err := a.newReq(ctx, http.MethodGet, "/models", nil)
	if err != nil {
		return nil, err
	}
	resp, err := a.client.Do(r)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, upstreamError(a.name, resp)
	}
	var body struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	out := make([]core.ModelInfo, 0, len(body.Data))
	for _, m := range body.Data {
		out = append(out, core.ModelInfo{ID: a.name + "/" + strings.TrimPrefix(m.ID, "models/"), Harness: "raw"})
	}
	return out, nil
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model          string        `json:"model"`
	Messages       []chatMessage `json:"messages"`
	Stream         bool          `json:"stream,omitempty"`
	StreamOptions  any           `json:"stream_options,omitempty"`
	MaxTokens      int           `json:"max_tokens,omitempty"`
	Temperature    *float64      `json:"temperature,omitempty"`
	TopP           *float64      `json:"top_p,omitempty"`
	Stop           []string      `json:"stop,omitempty"`
	ResponseFormat any           `json:"response_format,omitempty"`
}

// Body builds the upstream request body.
func (a *Adapter) Body(req *core.Request, stream bool) chatRequest {
	sys := req.System
	if len(req.Schema) > 0 && !a.NativeSchema {
		if sys != "" {
			sys += "\n\n"
		}
		sys += schema.Instruction(req.Schema)
	}
	var msgs []chatMessage
	if sys != "" {
		msgs = append(msgs, chatMessage{Role: "system", Content: sys})
	}
	for _, m := range req.Messages {
		msgs = append(msgs, chatMessage{Role: m.Role, Content: m.Text()})
	}
	body := chatRequest{
		Model: req.Model, Messages: msgs, Stream: stream,
		MaxTokens: req.MaxTokens, Temperature: req.Temperature, TopP: req.TopP, Stop: req.Stop,
	}
	if stream {
		body.StreamOptions = map[string]any{"include_usage": true}
	}
	if len(req.Schema) > 0 && a.NativeSchema {
		body.ResponseFormat = map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name":   "sidecar_response",
				"schema": json.RawMessage(req.Schema),
			},
		}
	}
	return body
}

func (a *Adapter) Run(ctx context.Context, req *core.Request, emit core.Emit) (*core.Result, error) {
	stream := emit != nil
	r, err := a.newReq(ctx, http.MethodPost, "/chat/completions", a.Body(req, stream))
	if err != nil {
		return nil, err
	}
	resp, err := a.client.Do(r)
	if err != nil {
		return nil, a.unreachable(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, upstreamError(a.name, resp)
	}
	if !stream {
		var body struct {
			Choices []struct {
				Message      chatMessage `json:"message"`
				FinishReason string      `json:"finish_reason"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return nil, core.Errorf(http.StatusBadGateway, "api_error", "%s: bad response: %v", a.name, err)
		}
		if len(body.Choices) == 0 {
			return nil, core.Errorf(http.StatusBadGateway, "api_error", "%s: response has no choices", a.name)
		}
		res := &core.Result{Text: body.Choices[0].Message.Content, StopReason: stopReason(body.Choices[0].FinishReason)}
		if body.Usage != nil {
			res.Usage = core.Usage{InputTokens: body.Usage.PromptTokens, OutputTokens: body.Usage.CompletionTokens}
		}
		return res, nil
	}

	res := &core.Result{StopReason: "end_turn"}
	var text strings.Builder
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64<<10), 8<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason *string `json:"finish_reason"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(data), &chunk) != nil {
			continue
		}
		for _, c := range chunk.Choices {
			if c.Delta.Content != "" {
				text.WriteString(c.Delta.Content)
				emit(c.Delta.Content)
			}
			if c.FinishReason != nil && *c.FinishReason != "" {
				res.StopReason = stopReason(*c.FinishReason)
			}
		}
		if chunk.Usage != nil {
			res.Usage = core.Usage{InputTokens: chunk.Usage.PromptTokens, OutputTokens: chunk.Usage.CompletionTokens}
		}
	}
	if err := sc.Err(); err != nil && ctx.Err() == nil {
		return nil, core.Errorf(http.StatusBadGateway, "api_error", "%s: stream broke: %v", a.name, err)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	res.Text = text.String()
	return res, nil
}

func stopReason(finish string) string {
	switch finish {
	case "length":
		return "max_tokens"
	case "stop", "":
		return "end_turn"
	default:
		return "end_turn"
	}
}

func upstreamError(name string, resp *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	msg := strings.TrimSpace(string(b))
	e := &core.Error{Status: http.StatusBadGateway, Type: "api_error",
		Message: fmt.Sprintf("%s returned %d: %s", name, resp.StatusCode, msg)}
	switch resp.StatusCode {
	case http.StatusTooManyRequests:
		e.Status, e.Type = http.StatusTooManyRequests, "rate_limit_error"
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
			e.RetryAfter = time.Duration(s) * time.Second
		}
	case http.StatusUnauthorized, http.StatusForbidden:
		e.Type = "authentication_error"
		e.Message += fmt.Sprintf(". Check the key for %s: run `sidecar setup` to save a new one", name)
	case http.StatusNotFound, http.StatusBadRequest:
		e.Status, e.Type = http.StatusBadRequest, "invalid_request_error"
		if strings.Contains(strings.ToLower(msg), "model") {
			e.Message += fmt.Sprintf(". GET /v1/models lists the models %s offers", name)
		}
	}
	return e
}

// unreachable explains a failed connection to the server.
func (a *Adapter) unreachable(err error) error {
	hint := ""
	if strings.Contains(err.Error(), "refused") || strings.Contains(err.Error(), "actively refused") {
		hint = fmt.Sprintf(". Nothing is answering at %s. If it's a local server like Ollama or LM Studio, start it and try again", a.baseURL)
	}
	return core.Errorf(http.StatusBadGateway, "api_error", "%s: %v%s", a.name, err, hint)
}
