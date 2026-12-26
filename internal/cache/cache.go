// Package cache saves answers so a repeated request can be answered without
// calling the backend again. It is used only when a request asks for it
// with use_cache.
package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/AK11105/sidecar/internal/core"
)

// DefaultTTL is how long an answer stays usable when the config sets nothing.
const DefaultTTL = 7 * 24 * time.Hour

// Entry is one saved answer.
type Entry struct {
	Text       string          `json:"text"`
	JSON       json.RawMessage `json:"json,omitempty"`
	StopReason string          `json:"stop_reason"`
	Usage      core.Usage      `json:"usage"`
	Created    time.Time       `json:"created"`
}

// Store keeps entries as files under dir/cache.
type Store struct {
	dir string
	ttl time.Duration
	now func() time.Time
}

// Open returns a store under dir. ttl <= 0 means DefaultTTL.
func Open(dir string, ttl time.Duration) *Store {
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	return &Store{dir: filepath.Join(dir, "cache"), ttl: ttl, now: time.Now}
}

// Key identifies a request by everything that can change its answer: the
// adapter, model, system prompt, messages, schema and sampling settings.
func Key(adapter string, req *core.Request) string {
	var schema any
	if len(req.Schema) > 0 {
		json.Unmarshal(req.Schema, &schema) // re-encoding below makes key order and spacing irrelevant
	}
	b, _ := json.Marshal(struct {
		Adapter     string         `json:"a"`
		Model       string         `json:"m"`
		System      string         `json:"s"`
		Messages    []core.Message `json:"msgs"`
		MaxTokens   int            `json:"max"`
		Temperature *float64       `json:"t"`
		TopP        *float64       `json:"p"`
		Stop        []string       `json:"stop"`
		Schema      any            `json:"schema"`
	}{adapter, req.Model, req.System, req.Messages, req.MaxTokens, req.Temperature, req.TopP, req.Stop, schema})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (s *Store) path(key string) string { return filepath.Join(s.dir, key+".json") }

// Get returns a fresh entry for key.
func (s *Store) Get(key string) (*Entry, bool) {
	b, err := os.ReadFile(s.path(key))
	if err != nil {
		return nil, false
	}
	e := &Entry{}
	if json.Unmarshal(b, e) != nil {
		return nil, false
	}
	if s.now().Sub(e.Created) > s.ttl {
		os.Remove(s.path(key))
		return nil, false
	}
	return e, true
}

// Put saves an entry. Errors are ignored: caching never fails a request.
func (s *Store) Put(key string, e *Entry) {
	if e.Created.IsZero() {
		e.Created = s.now()
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return
	}
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	tmp := s.path(key) + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, s.path(key))
	}
}

// Clear removes every entry.
func (s *Store) Clear() error {
	err := os.RemoveAll(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
