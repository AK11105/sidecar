// Package schema makes an adapter's answer match a JSON Schema: it asks the
// backend for the shape, validates what comes back, and retries with the
// validation errors when the answer does not fit.
package schema

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/AK11105/sidecar/internal/core"
)

// DefaultRetries is how many times Sidecar asks again after an invalid answer.
const DefaultRetries = 2

// Compile checks that raw is a usable JSON Schema.
func Compile(raw json.RawMessage) (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("schema is not valid JSON: %w", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("sidecar://schema.json", doc); err != nil {
		return nil, fmt.Errorf("schema: %w", err)
	}
	s, err := c.Compile("sidecar://schema.json")
	if err != nil {
		return nil, fmt.Errorf("schema: %w", err)
	}
	return s, nil
}

// Extract finds the JSON value in a model's answer. It accepts bare JSON,
// JSON in a ``` code fence, or JSON with a short preamble.
func Extract(text string) (any, string, error) {
	t := strings.TrimSpace(text)
	if strings.HasPrefix(t, "```") {
		t = strings.TrimPrefix(t, "```")
		if i := strings.IndexByte(t, '\n'); i >= 0 {
			t = t[i+1:]
		}
		if i := strings.LastIndex(t, "```"); i >= 0 {
			t = t[:i]
		}
		t = strings.TrimSpace(t)
	}
	if v, err := decode(t); err == nil {
		return v, t, nil
	}
	if i := strings.IndexAny(t, "{["); i > 0 {
		if v, err := decode(t[i:]); err == nil {
			return v, strings.TrimSpace(t[i:]), nil
		}
	}
	_, err := decode(t)
	return nil, "", fmt.Errorf("answer is not JSON: %v", err)
}

func decode(s string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, fmt.Errorf("extra text after the JSON value")
	}
	// jsonschema works on plain numbers too, but keep json.Number for exactness.
	return v, nil
}

// Outcome is the result of an enforced run.
type Outcome struct {
	Result   *core.Result
	JSON     json.RawMessage // the validated value, compact
	Attempts int
}

// Enforce runs req on a, requiring the answer to match req.Schema. It retries
// up to retries times, telling the model what was wrong each time. When every
// attempt fails it returns a 422 error naming the last problem.
func Enforce(ctx context.Context, a core.Adapter, req *core.Request, retries int) (*Outcome, error) {
	s, err := Compile(req.Schema)
	if err != nil {
		return nil, core.Errorf(http.StatusBadRequest, "invalid_request_error", "%v", err)
	}
	if retries < 0 {
		retries = DefaultRetries
	}
	cur := req.Clone()
	var total core.Usage
	var problem string
	for attempt := 1; attempt <= retries+1; attempt++ {
		res, err := a.Run(ctx, cur, nil)
		if err != nil {
			return nil, err
		}
		total.InputTokens += res.Usage.InputTokens
		total.OutputTokens += res.Usage.OutputTokens

		v, clean, perr := Extract(res.Text)
		if perr == nil {
			if verr := s.Validate(normalize(v)); verr == nil {
				res.Usage = total
				return &Outcome{Result: res, JSON: compact(clean), Attempts: attempt}, nil
			} else {
				problem = verr.Error()
			}
		} else {
			problem = perr.Error()
		}
		cur.Messages = append(cur.Messages,
			core.TextMessage("assistant", res.Text),
			core.TextMessage("user", "Your answer did not match the required JSON Schema:\n"+problem+
				"\n\nReply again with only a JSON value that matches the schema, and nothing else."),
		)
	}
	return nil, &core.Error{
		Status:  http.StatusUnprocessableEntity,
		Type:    "schema_error",
		Message: fmt.Sprintf("no answer matched the schema after %d attempts: %s", retries+1, problem),
	}
}

// normalize turns json.Number values into float64 or int64 for validation.
func normalize(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			t[k] = normalize(x)
		}
		return t
	case []any:
		for i, x := range t {
			t[i] = normalize(x)
		}
		return t
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i
		}
		f, _ := t.Float64()
		return f
	}
	return v
}

func compact(s string) json.RawMessage {
	var b bytes.Buffer
	if err := json.Compact(&b, []byte(s)); err != nil {
		return json.RawMessage(s)
	}
	return b.Bytes()
}

// Instruction is the text Sidecar adds to the system prompt for backends
// with no native schema support.
func Instruction(raw json.RawMessage) string {
	return "Reply with only a JSON value, with no other text and no code fence, that matches this JSON Schema:\n" + string(raw)
}
