// Package usage appends one JSON line per request to usage.jsonl.
// Prompt text is never logged.
package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Entry is one logged request.
type Entry struct {
	Time         time.Time `json:"time"`
	Endpoint     string    `json:"endpoint"`
	Adapter      string    `json:"adapter,omitempty"`
	Model        string    `json:"model,omitempty"`
	InputTokens  int       `json:"input_tokens,omitempty"`
	OutputTokens int       `json:"output_tokens,omitempty"`
	Attempts     int       `json:"attempts,omitempty"`
	Cache        string    `json:"cache,omitempty"`
	Session      string    `json:"session,omitempty"`
	Millis       int64     `json:"ms"`
	Status       int       `json:"status"`
	Error        string    `json:"error,omitempty"`
}

// Log writes entries to a file. A nil *Log drops them.
type Log struct {
	mu   sync.Mutex
	path string
}

// Open returns a log that appends to dir/usage.jsonl.
func Open(dir string) *Log { return &Log{path: filepath.Join(dir, "usage.jsonl")} }

// Add appends an entry. Errors are ignored: logging never fails a request.
func (l *Log) Add(e Entry) {
	if l == nil {
		return
	}
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	f.Write(append(b, '\n'))
}
