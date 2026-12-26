// Package session keeps named conversations, so a caller can send only the
// new message and Sidecar supplies the rest. Adapters that can resume their
// own conversation (Claude Code) do that instead of resending history.
package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/AK11105/sidecar/internal/core"
)

var validName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// ValidName reports whether name can name a session.
func ValidName(name string) bool { return validName.MatchString(name) }

// Session is one saved conversation.
type Session struct {
	Name     string         `json:"name"`
	Adapter  string         `json:"adapter"`
	Model    string         `json:"model"`
	NativeID string         `json:"native_id,omitempty"` // the backend's own session id, if it keeps one
	History  []core.Message `json:"history"`
	Created  time.Time      `json:"created"`
	Updated  time.Time      `json:"updated"`
}

// Store saves sessions as JSON files under dir/sessions.
type Store struct {
	dir   string
	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

// Open returns a store under dir.
func Open(dir string) *Store {
	return &Store{dir: filepath.Join(dir, "sessions"), locks: map[string]*sync.Mutex{}}
}

// Lock serialises requests on one session. Call the returned func to unlock.
func (s *Store) Lock(name string) func() {
	s.mu.Lock()
	l, ok := s.locks[name]
	if !ok {
		l = &sync.Mutex{}
		s.locks[name] = l
	}
	s.mu.Unlock()
	l.Lock()
	return l.Unlock
}

func (s *Store) path(name string) string { return filepath.Join(s.dir, name+".json") }

// WorkDir is an empty folder the backend runs in for this session, so its
// own saved conversations stay grouped.
func (s *Store) WorkDir(name string) (string, error) {
	d := filepath.Join(s.dir, name+".work")
	return d, os.MkdirAll(d, 0o700)
}

// Load reads a session. ok is false when it does not exist.
func (s *Store) Load(name string) (sess *Session, ok bool, err error) {
	if !ValidName(name) {
		return nil, false, badName(name)
	}
	b, err := os.ReadFile(s.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	sess = &Session{}
	if err := json.Unmarshal(b, sess); err != nil {
		return nil, false, fmt.Errorf("session %q: %w", name, err)
	}
	return sess, true, nil
}

// Save writes a session.
func (s *Store) Save(sess *Session) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path(sess.Name) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(sess.Name))
}

// Delete removes a session and its work folder. ok is false when it did not exist.
func (s *Store) Delete(name string) (bool, error) {
	if !ValidName(name) {
		return false, badName(name)
	}
	err := os.Remove(s.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	os.RemoveAll(filepath.Join(s.dir, name+".work"))
	return true, nil
}

// List returns every session, newest first.
func (s *Store) List() ([]*Session, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []*Session
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || e.IsDir() || !ValidName(name) {
			continue
		}
		if sess, ok, err := s.Load(name); err == nil && ok {
			out = append(out, sess)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out, nil
}

func badName(name string) error {
	return core.Errorf(http.StatusBadRequest, "invalid_request_error",
		"session name %q must be 1 to 64 letters, digits, - or _", name)
}

// Adapter runs requests inside a session. The request carries only the new
// turns; Adapter adds the history, or resumes the backend's own conversation
// when the backend can.
type Adapter struct {
	Inner   core.Adapter
	Session *Session
	WorkDir string
}

func (a *Adapter) Name() string    { return a.Inner.Name() }
func (a *Adapter) Harness() string { return a.Inner.Harness() }
func (a *Adapter) Models(ctx context.Context) ([]core.ModelInfo, error) {
	return a.Inner.Models(ctx)
}

func (a *Adapter) Run(ctx context.Context, req *core.Request, emit core.Emit) (*core.Result, error) {
	if r, ok := a.Inner.(core.Resumer); ok && r.CanResume() {
		res, id, err := r.RunResume(ctx, req, a.Session.NativeID, a.WorkDir, emit)
		if err != nil {
			return nil, err
		}
		if id != "" {
			a.Session.NativeID = id
		}
		return res, nil
	}
	full := req.Clone()
	full.Messages = append(append([]core.Message(nil), a.Session.History...), req.Messages...)
	return a.Inner.Run(ctx, full, emit)
}
