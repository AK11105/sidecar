package claudecode

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/AK11105/sidecar/internal/core"
)

// Warm processes: Claude Code takes a moment to start, so with warm > 0 the
// adapter keeps that many `claude -p` processes started and waiting on stdin
// for each model, system prompt and schema it has seen. A request takes a
// waiting process, writes its message as stream-json and reads the answer;
// a replacement starts in the background. Each process answers one request,
// so no request sees another's context.

const (
	maxPools    = 8                // distinct (model, system prompt, schema) keys kept warm
	maxIdleAge  = 15 * time.Minute // a waiting process older than this is replaced
	warmStartup = 2 * time.Minute  // give up on a warm process that never answers
)

type warmProc struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  io.ReadCloser
	stderr  *bytes.Buffer
	dir     string // holds the system prompt file and is the working folder's parent
	started time.Time
	done    chan struct{} // closed when the process exits
}

func (w *warmProc) alive() bool {
	select {
	case <-w.done:
		return false
	default:
		return time.Since(w.started) < maxIdleAge
	}
}

func (w *warmProc) kill() {
	if w.cmd.Process != nil {
		w.cmd.Process.Kill()
	}
	<-w.done
	os.RemoveAll(w.dir)
}

type pool struct {
	idle    []*warmProc
	lastUse time.Time
}

type warmPools struct {
	mu    sync.Mutex
	size  int
	pools map[string]*pool
	start func(req *core.Request) (*warmProc, error)
}

func poolKey(req *core.Request) string {
	h := sha256.New()
	h.Write([]byte(req.Model))
	h.Write([]byte{0})
	h.Write([]byte(req.System))
	h.Write([]byte{0})
	h.Write(req.Schema)
	return hex.EncodeToString(h.Sum(nil))
}

// take returns a waiting process for req, or nil when none is ready. It
// tops the pool up in the background either way.
func (p *warmPools) take(req *core.Request) *warmProc {
	key := poolKey(req)
	p.mu.Lock()
	pl, ok := p.pools[key]
	if !ok {
		p.evictLocked()
		pl = &pool{}
		p.pools[key] = pl
	}
	pl.lastUse = time.Now()
	var got *warmProc
	for len(pl.idle) > 0 && got == nil {
		w := pl.idle[0]
		pl.idle = pl.idle[1:]
		if w.alive() {
			got = w
		} else {
			go w.kill()
		}
	}
	need := p.size - len(pl.idle)
	p.mu.Unlock()

	tmpl := req.Clone()
	tmpl.Messages = nil
	for i := 0; i < need; i++ {
		go p.add(key, tmpl)
	}
	return got
}

func (p *warmPools) add(key string, tmpl *core.Request) {
	w, err := p.start(tmpl)
	if err != nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	pl, ok := p.pools[key]
	if !ok || len(pl.idle) >= p.size {
		go w.kill()
		return
	}
	pl.idle = append(pl.idle, w)
}

func (p *warmPools) evictLocked() {
	for len(p.pools) >= maxPools {
		var oldest string
		var t time.Time
		for k, pl := range p.pools {
			if oldest == "" || pl.lastUse.Before(t) {
				oldest, t = k, pl.lastUse
			}
		}
		for _, w := range p.pools[oldest].idle {
			go w.kill()
		}
		delete(p.pools, oldest)
	}
}

func (p *warmPools) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, pl := range p.pools {
		for _, w := range pl.idle {
			w.kill()
		}
		delete(p.pools, k)
	}
}

// SetWarm keeps n processes waiting per model, system prompt and schema.
// n = 0 turns warm processes off.
func (a *Adapter) SetWarm(n int) {
	if n <= 0 {
		a.warm = nil
		return
	}
	a.warm = &warmPools{size: n, pools: map[string]*pool{}, start: a.startWarm}
}

// Close stops any waiting processes.
func (a *Adapter) Close() {
	if a.warm != nil {
		a.warm.close()
	}
}

// startWarm starts a process that waits for one stream-json message.
func (a *Adapter) startWarm(req *core.Request) (*warmProc, error) {
	dir, err := os.MkdirTemp("", "sidecar-warm-")
	if err != nil {
		return nil, err
	}
	work := filepath.Join(dir, "work")
	sysFile := filepath.Join(dir, "system.txt")
	sys := req.System
	if strings.TrimSpace(sys) == "" {
		sys = DefaultSystemPrompt
	}
	if err := os.Mkdir(work, 0o700); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	if err := os.WriteFile(sysFile, []byte(sys), 0o600); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	args := append(Args(req, sysFile, Options{}), "--input-format", "stream-json")
	cmd := exec.Command(a.bin, args...)
	cmd.Dir = work
	// Don't let a child process that keeps stderr open hold up Wait.
	cmd.WaitDelay = 2 * time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	stderr := &bytes.Buffer{}
	cmd.Stderr = &limitedWriter{w: stderr, n: 16 << 10}
	if err := cmd.Start(); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	w := &warmProc{cmd: cmd, stdin: stdin, stdout: stdout, stderr: stderr, dir: dir, started: time.Now(), done: make(chan struct{})}
	go func() {
		cmd.Wait()
		close(w.done)
	}()
	return w, nil
}

// userLine is the stream-json message Claude Code reads on stdin.
func userLine(prompt string) []byte {
	b, _ := json.Marshal(map[string]any{
		"type":    "user",
		"message": map[string]any{"role": "user", "content": prompt},
	})
	return append(b, '\n')
}

// runWarm answers req on a waiting process. ok is false when the process
// could not be used, and the caller should start a fresh one instead.
func (a *Adapter) runWarm(ctx context.Context, w *warmProc, req *core.Request, emit core.Emit) (res *core.Result, ok bool, err error) {
	defer func() { go w.kill() }()
	if _, err := w.stdin.Write(userLine(Prompt(req.Messages))); err != nil {
		return nil, false, nil
	}
	w.stdin.Close()

	p := &parser{emit: emit, streaming: len(req.Schema) == 0}
	readDone := make(chan error, 1)
	go func() { readDone <- p.read(w.stdout) }()
	select {
	case <-readDone:
	case <-ctx.Done():
		w.cmd.Process.Kill()
		<-readDone
		return nil, true, ctx.Err()
	case <-time.After(warmStartup + 10*time.Minute):
		w.cmd.Process.Kill()
		<-readDone
		return nil, true, core.Errorf(http.StatusGatewayTimeout, "api_error", "Claude Code did not answer in time")
	}
	if p.result == nil {
		if p.streamed.Len() == 0 {
			return nil, false, nil // it died before answering; let the caller retry cold
		}
		return nil, true, core.Errorf(http.StatusBadGateway, "api_error", "Claude Code stopped mid-answer: %s", strings.TrimSpace(w.stderr.String()))
	}
	res, err = p.finish()
	if err != nil {
		return nil, true, err
	}
	res.Ignored = Ignored(req)
	return res, true, nil
}
