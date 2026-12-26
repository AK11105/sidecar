package cache

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/AK11105/sidecar/internal/core"
)

func TestKeyAndExpiry(t *testing.T) {
	r1 := &core.Request{Model: "m", Messages: []core.Message{core.TextMessage("user", "hi")}, Schema: json.RawMessage(`{"type":"object", "required":["a"]}`)}
	r2 := &core.Request{Model: "m", Messages: []core.Message{core.TextMessage("user", "hi")}, Schema: json.RawMessage(`{"required":["a"],"type":"object"}`)}
	if Key("a", r1) != Key("a", r2) {
		t.Error("schema key order should not change the key")
	}
	if Key("a", r1) == Key("b", r1) {
		t.Error("adapter should change the key")
	}
	temp := 0.1
	r3 := *r1
	r3.Temperature = &temp
	if Key("a", r1) == Key("a", &r3) {
		t.Error("temperature should change the key")
	}

	s := Open(t.TempDir(), time.Hour)
	now := time.Now()
	s.now = func() time.Time { return now }
	s.Put("k", &Entry{Text: "x"})
	if e, ok := s.Get("k"); !ok || e.Text != "x" {
		t.Fatal("fresh entry missing")
	}
	s.now = func() time.Time { return now.Add(2 * time.Hour) }
	if _, ok := s.Get("k"); ok {
		t.Error("expired entry returned")
	}
}
