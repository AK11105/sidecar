package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strings"
	"time"

	"github.com/AK11105/sidecar/internal/config"
)

// selftest runs live checks against a running Sidecar: real requests to a
// real backend. They use a little of the plan or quota behind the model.
func selftest(args []string) error {
	fs := flag.NewFlagSet("selftest", flag.ExitOnError)
	model := fs.String("model", "", "model to test, for example claude-code/haiku (default: the default adapter's sonnet)")
	base := fs.String("url", "", "Sidecar's address (default from config)")
	fs.Parse(args)

	c, err := config.Load()
	if err != nil {
		return err
	}
	if *base == "" {
		*base = "http://" + c.Listen
	}
	if *model == "" {
		if c.DefaultAdapter == "" {
			return fmt.Errorf("no default_adapter in the config; pass --model adapter/model")
		}
		*model = c.DefaultAdapter + "/sonnet"
	}
	tok, err := config.Token()
	if err != nil {
		return err
	}
	t := &tester{base: strings.TrimRight(*base, "/"), token: tok, model: *model,
		client: &http.Client{Timeout: 5 * time.Minute}}
	fmt.Printf("Testing %s with %s\n\n", t.base, t.model)

	t.check("health", t.health)
	if t.failed > 0 {
		return fmt.Errorf("Sidecar is not answering at %s; start it with `sidecar serve` in another window", t.base)
	}
	t.check("refuses a request without the token", t.noToken)
	t.check("models list includes the model", t.models)
	t.check("plain message (/v1/messages)", t.plainMessage)
	t.check("streamed message (/v1/messages)", t.streamedMessage)
	t.check("plain chat (/v1/chat/completions)", t.plainChat)
	t.check("schema override (/sidecar/run)", t.schemaRun)
	t.check("schema override (/v1/messages)", t.schemaMessages)
	t.check("session remembers an earlier turn", t.session)
	t.check("cache: off without use_cache, hit on a repeat with it", t.cache)

	fmt.Printf("\n%d passed, %d failed\n", t.passed, t.failed)
	if t.failed > 0 {
		return fmt.Errorf("%d checks failed", t.failed)
	}
	return nil
}

type tester struct {
	base, token, model string
	client             *http.Client
	passed, failed     int
}

func (t *tester) check(name string, f func() (string, error)) {
	start := time.Now()
	note, err := f()
	d := time.Since(start).Round(100 * time.Millisecond)
	if err != nil {
		t.failed++
		fmt.Printf("FAIL  %s (%s): %v\n", name, d, err)
		return
	}
	t.passed++
	if note != "" {
		note = ": " + note
	}
	fmt.Printf("PASS  %s (%s)%s\n", name, d, note)
}

// do sends a request and returns the status, headers and body.
func (t *tester) do(method, path string, body any, auth bool) (int, http.Header, []byte, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, t.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if auth {
		req.Header.Set("x-api-key", t.token)
	}
	resp, err := t.client.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, b, err
}

func (t *tester) ok(method, path string, body any) (http.Header, map[string]any, error) {
	status, h, b, err := t.do(method, path, body, true)
	if err != nil {
		return nil, nil, err
	}
	if status != http.StatusOK {
		return h, nil, fmt.Errorf("status %d: %s", status, short(b))
	}
	var v map[string]any
	json.Unmarshal(b, &v)
	return h, v, nil
}

func short(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300] + "..."
	}
	return s
}

func messageText(v map[string]any) string {
	content, _ := v["content"].([]any)
	if len(content) == 0 {
		return ""
	}
	block, _ := content[0].(map[string]any)
	s, _ := block["text"].(string)
	return s
}

func user(text string) []map[string]any {
	return []map[string]any{{"role": "user", "content": text}}
}

func (t *tester) health() (string, error) {
	_, v, err := t.ok(http.MethodGet, "/sidecar/health", nil)
	if err != nil {
		return "", fmt.Errorf("%w (is `sidecar serve` running?)", err)
	}
	return fmt.Sprint("version ", v["version"]), nil
}

func (t *tester) noToken() (string, error) {
	status, _, _, err := t.do(http.MethodGet, "/v1/models", nil, false)
	if err != nil {
		return "", err
	}
	if status != http.StatusUnauthorized {
		return "", fmt.Errorf("status %d, want 401", status)
	}
	return "", nil
}

func (t *tester) models() (string, error) {
	_, v, err := t.ok(http.MethodGet, "/v1/models", nil)
	if err != nil {
		return "", err
	}
	data, _ := v["data"].([]any)
	prefix, _, _ := strings.Cut(t.model, "/")
	for _, m := range data {
		id, _ := m.(map[string]any)["id"].(string)
		if id == t.model || strings.HasPrefix(id, prefix+"/") {
			return fmt.Sprintf("%d models", len(data)), nil
		}
	}
	return "", fmt.Errorf("no model from %q among %d", prefix, len(data))
}

func (t *tester) plainMessage() (string, error) {
	h, v, err := t.ok(http.MethodPost, "/v1/messages", map[string]any{"model": t.model, "max_tokens": 50,
		"messages": user("Reply with only the word PONG.")})
	if err != nil {
		return "", err
	}
	text := messageText(v)
	if !strings.Contains(strings.ToUpper(text), "PONG") {
		return "", fmt.Errorf("answer %q does not contain PONG", text)
	}
	usage, _ := v["usage"].(map[string]any)
	return fmt.Sprintf("%q, %v tokens in, ignored settings: %q", strings.TrimSpace(text), usage["input_tokens"], h.Get("x-sidecar-ignored")), nil
}

func (t *tester) streamedMessage() (string, error) {
	b, _ := json.Marshal(map[string]any{"model": t.model, "max_tokens": 100, "stream": true,
		"messages": user("Count from 1 to 5, separated by spaces.")})
	req, _ := http.NewRequest(http.MethodPost, t.base+"/v1/messages", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", t.token)
	start := time.Now()
	resp, err := t.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("status %d: %s", resp.StatusCode, short(body))
	}
	var deltas int
	var first time.Duration
	var text strings.Builder
	stopped := false
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		var e map[string]any
		json.Unmarshal([]byte(data), &e)
		switch e["type"] {
		case "content_block_delta":
			if deltas == 0 {
				first = time.Since(start)
			}
			deltas++
			d, _ := e["delta"].(map[string]any)
			s, _ := d["text"].(string)
			text.WriteString(s)
		case "message_stop":
			stopped = true
		case "error":
			return "", fmt.Errorf("stream error: %s", data)
		}
	}
	if !stopped || deltas == 0 || !strings.Contains(text.String(), "5") {
		return "", fmt.Errorf("stream ended badly: %d pieces, stop=%v, text %q", deltas, stopped, text.String())
	}
	return fmt.Sprintf("%d pieces, first after %s", deltas, first.Round(100*time.Millisecond)), nil
}

func (t *tester) plainChat() (string, error) {
	_, v, err := t.ok(http.MethodPost, "/v1/chat/completions", map[string]any{"model": t.model,
		"messages": []map[string]any{{"role": "system", "content": "Answer in one word."}, {"role": "user", "content": "What colour is the sky on a clear day?"}}})
	if err != nil {
		return "", err
	}
	choices, _ := v["choices"].([]any)
	if len(choices) == 0 {
		return "", fmt.Errorf("no choices")
	}
	msg, _ := choices[0].(map[string]any)["message"].(map[string]any)
	text, _ := msg["content"].(string)
	if !strings.Contains(strings.ToLower(text), "blue") {
		return "", fmt.Errorf("answer %q does not say blue", text)
	}
	return fmt.Sprintf("%q", strings.TrimSpace(text)), nil
}

var colorsSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"colors": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 3, "maxItems": 3},
	},
	"required":             []string{"colors"},
	"additionalProperties": false,
}

func (t *tester) schemaRun() (string, error) {
	status, h, b, err := t.do(http.MethodPost, "/sidecar/run", map[string]any{"model": t.model,
		"prompt": "Name the three primary colours of light.", "schema": colorsSchema}, true)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("status %d: %s", status, short(b))
	}
	var v struct {
		Colors []string `json:"colors"`
	}
	if err := json.Unmarshal(b, &v); err != nil || len(v.Colors) != 3 {
		return "", fmt.Errorf("body %s does not match the schema", short(b))
	}
	return fmt.Sprintf("%s in %s attempt(s)", strings.TrimSpace(string(b)), h.Get("x-sidecar-attempts")), nil
}

func (t *tester) schemaMessages() (string, error) {
	h, v, err := t.ok(http.MethodPost, "/v1/messages", map[string]any{"model": t.model, "max_tokens": 200,
		"messages": user("Name the three primary colours of paint."), "sidecar": map[string]any{"schema": colorsSchema}})
	if err != nil {
		return "", err
	}
	var out struct {
		Colors []string `json:"colors"`
	}
	text := messageText(v)
	if err := json.Unmarshal([]byte(text), &out); err != nil || len(out.Colors) != 3 {
		return "", fmt.Errorf("text %q does not match the schema", text)
	}
	return fmt.Sprintf("%s in %s attempt(s)", text, h.Get("x-sidecar-attempts")), nil
}

func (t *tester) session() (string, error) {
	name := fmt.Sprintf("selftest-%d", rand.Intn(1_000_000))
	n := 10 + rand.Intn(80)
	defer t.do(http.MethodDelete, "/sidecar/sessions/"+name, nil, true)
	if _, _, err := t.ok(http.MethodPost, "/v1/messages", map[string]any{"model": t.model, "max_tokens": 50,
		"messages": user(fmt.Sprintf("Remember the number %d. Reply with only OK.", n)), "sidecar": map[string]any{"session": name}}); err != nil {
		return "", fmt.Errorf("first turn: %w", err)
	}
	_, v, err := t.ok(http.MethodPost, "/v1/messages", map[string]any{"model": t.model, "max_tokens": 50,
		"messages": user("What number did I ask you to remember? Reply with only the number."), "sidecar": map[string]any{"session": name}})
	if err != nil {
		return "", fmt.Errorf("second turn: %w", err)
	}
	text := messageText(v)
	if !strings.Contains(text, fmt.Sprint(n)) {
		return "", fmt.Errorf("second answer %q does not contain %d", text, n)
	}
	_, s, err := t.ok(http.MethodGet, "/sidecar/sessions/"+name, nil)
	if err != nil {
		return "", err
	}
	hist, _ := s["history"].([]any)
	if len(hist) != 4 {
		return "", fmt.Errorf("saved history has %d turns, want 4", len(hist))
	}
	status, _, _, err := t.do(http.MethodDelete, "/sidecar/sessions/"+name, nil, true)
	if err != nil || status != http.StatusNoContent {
		return "", fmt.Errorf("delete: status %d, %v", status, err)
	}
	return fmt.Sprintf("remembered %d", n), nil
}

func (t *tester) cache() (string, error) {
	prompt := fmt.Sprintf("Reply with only this code: %d", rand.Intn(1_000_000))
	body := func(useCache bool) map[string]any {
		return map[string]any{"model": t.model, "prompt": prompt, "use_cache": useCache}
	}
	h, _, err := t.ok(http.MethodPost, "/sidecar/run", body(false))
	if err != nil {
		return "", err
	}
	if c := h.Get("x-sidecar-cache"); c != "" {
		return "", fmt.Errorf("request without use_cache reported cache %q", c)
	}
	if h, _, err = t.ok(http.MethodPost, "/sidecar/run", body(true)); err != nil {
		return "", err
	}
	if c := h.Get("x-sidecar-cache"); c != "miss" {
		return "", fmt.Errorf("first use_cache request reported %q, want miss", c)
	}
	start := time.Now()
	if h, _, err = t.ok(http.MethodPost, "/sidecar/run", body(true)); err != nil {
		return "", err
	}
	if c := h.Get("x-sidecar-cache"); c != "hit" {
		return "", fmt.Errorf("repeat reported %q, want hit", c)
	}
	return fmt.Sprintf("hit answered in %s", time.Since(start).Round(time.Millisecond)), nil
}
