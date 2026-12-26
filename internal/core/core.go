// Package core holds the request, response and error types shared by every
// part of Sidecar. Requests are Messages-shaped: a system prompt kept apart
// from a list of user and assistant turns made of content blocks.
package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Block is one piece of a message. Sidecar handles text blocks; others are reported as ignored.
type Block struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// Message is one turn of a conversation.
type Message struct {
	Role    string  `json:"role"` // "user" or "assistant"
	Content []Block `json:"content"`
}

// Text joins the message's text blocks with newlines.
func (m Message) Text() string {
	var parts []string
	for _, c := range m.Content {
		if c.Type == "text" {
			parts = append(parts, c.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// TextMessage builds a message with a single text block.
func TextMessage(role, text string) Message {
	return Message{Role: role, Content: []Block{{Type: "text", Text: text}}}
}

// Request is what an adapter runs.
type Request struct {
	// Model is the backend's own model name, without the adapter prefix.
	Model       string
	System      string
	Messages    []Message
	MaxTokens   int
	Temperature *float64
	TopP        *float64
	Stop        []string
	// Schema, when set, is a JSON Schema the answer must match.
	Schema json.RawMessage
}

// Clone returns a copy whose message list can be appended to safely.
func (r *Request) Clone() *Request {
	c := *r
	c.Messages = append([]Message(nil), r.Messages...)
	return &c
}

// Usage counts tokens, where the backend reports them.
type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// Result is the finished answer.
type Result struct {
	Text       string
	StopReason string // "end_turn", "max_tokens", "stop_sequence"
	Usage      Usage
	// Ignored lists request settings the backend could not honour.
	Ignored []string
}

// Emit receives streamed text as it arrives. It may be nil.
type Emit func(text string)

// ModelInfo describes one model an adapter offers.
type ModelInfo struct {
	ID      string `json:"id"`
	Harness string `json:"harness"` // "cli" or "raw"
}

// Adapter runs requests against one backend.
type Adapter interface {
	Name() string
	Harness() string
	Models(ctx context.Context) ([]ModelInfo, error)
	Run(ctx context.Context, req *Request, emit Emit) (*Result, error)
}

// Resumer is an adapter that can continue its own saved conversation, so a
// session need not resend its history.
type Resumer interface {
	CanResume() bool
	// RunResume runs the new turns in req. id is the backend's session id
	// from an earlier call, or empty for a new session; workDir is a folder
	// kept for the session. It returns the session id to use next time.
	RunResume(ctx context.Context, req *Request, id, workDir string, emit Emit) (*Result, string, error)
}

// Error is an error with an HTTP status and an API error type.
type Error struct {
	Status     int
	Type       string // Anthropic-style: invalid_request_error, rate_limit_error, api_error, ...
	Message    string
	RetryAfter time.Duration
}

func (e *Error) Error() string { return e.Message }

// Errorf builds an Error.
func Errorf(status int, typ, format string, args ...any) *Error {
	return &Error{Status: status, Type: typ, Message: fmt.Sprintf(format, args...)}
}

// AsError turns any error into an *Error.
func AsError(err error) *Error {
	if err == nil {
		return nil
	}
	if e, ok := err.(*Error); ok {
		return e
	}
	return &Error{Status: http.StatusBadGateway, Type: "api_error", Message: err.Error()}
}
