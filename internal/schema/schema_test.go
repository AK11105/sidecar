package schema

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/AK11105/sidecar/internal/core"
	"github.com/AK11105/sidecar/internal/testutil"
)

const itemsSchema = `{"type":"object","properties":{"items":{"type":"array","items":{"type":"string"}}},"required":["items"]}`

func req() *core.Request {
	return &core.Request{Messages: []core.Message{core.TextMessage("user", "list")}, Schema: json.RawMessage(itemsSchema)}
}

func TestExtract(t *testing.T) {
	for _, in := range []string{
		`{"a":1}`,
		"```json\n{\"a\":1}\n```",
		"Here you go:\n{\"a\":1}",
	} {
		_, clean, err := Extract(in)
		if err != nil || clean != `{"a":1}` {
			t.Errorf("Extract(%q) = %q, %v", in, clean, err)
		}
	}
	if _, _, err := Extract("no json here"); err == nil {
		t.Error("expected an error for text with no JSON")
	}
}

func TestEnforceFirstTry(t *testing.T) {
	f := &testutil.Fake{NameValue: "x", Replies: []string{`{"items":["a","b"]}`}}
	o, err := Enforce(context.Background(), f, req(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if o.Attempts != 1 || string(o.JSON) != `{"items":["a","b"]}` {
		t.Fatalf("got %d attempts, %s", o.Attempts, o.JSON)
	}
}

func TestEnforceRetriesWithErrors(t *testing.T) {
	f := &testutil.Fake{NameValue: "x", Replies: []string{`{"items":[1]}`, "sure!", "```\n{\"items\":[\"ok\"]}\n```"}}
	o, err := Enforce(context.Background(), f, req(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if o.Attempts != 3 || string(o.JSON) != `{"items":["ok"]}` {
		t.Fatalf("got %d attempts, %s", o.Attempts, o.JSON)
	}
	last := f.Requests[2]
	if n := len(last.Messages); n != 5 {
		t.Fatalf("third request has %d messages, want 5", n)
	}
	if !strings.Contains(last.Messages[2].Text(), "did not match") {
		t.Errorf("retry message does not explain the problem: %q", last.Messages[2].Text())
	}
	if o.Result.Usage.InputTokens != 30 {
		t.Errorf("usage not summed: %+v", o.Result.Usage)
	}
}

func TestEnforceGivesUp(t *testing.T) {
	f := &testutil.Fake{NameValue: "x", Replies: []string{`{"items":"nope"}`}}
	_, err := Enforce(context.Background(), f, req(), 1)
	e, ok := err.(*core.Error)
	if !ok || e.Status != 422 {
		t.Fatalf("want a 422 error, got %v", err)
	}
	if len(f.Requests) != 2 {
		t.Errorf("made %d attempts, want 2", len(f.Requests))
	}
}

func TestEnforceBadSchema(t *testing.T) {
	r := req()
	r.Schema = json.RawMessage(`{"type": 5}`)
	_, err := Enforce(context.Background(), &testutil.Fake{NameValue: "x", Replies: []string{"{}"}}, r, 0)
	if e, ok := err.(*core.Error); !ok || e.Status != 400 {
		t.Fatalf("want a 400 error, got %v", err)
	}
}
