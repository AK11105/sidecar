// Package control is the settings API behind the Sidecar app. It changes
// the config file and applies the change to the running Sidecar at once,
// without a restart.
package control

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/AK11105/sidecar/internal/prereq"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AK11105/sidecar/internal/api"
	"github.com/AK11105/sidecar/internal/config"
	"github.com/AK11105/sidecar/internal/router"
	"github.com/AK11105/sidecar/internal/service"
	"github.com/AK11105/sidecar/internal/setup"
	"github.com/AK11105/sidecar/internal/usage"
)

// Options wires a Control to the running server.
type Options struct {
	Server  *api.Server
	Config  *config.Config
	Cleanup func() // releases the current router's resources
	Dir     string // Sidecar's data folder
	LogFile string // where this process logs; empty for the terminal
	// AsService is true when this process was started at login.
	AsService bool
	// Shutdown stops this process gracefully.
	Shutdown func()
	// StartDetached starts another Sidecar in the background that waits
	// for this one's port, for restarts and hand-overs.
	StartDetached func() error
	// Build turns a config into a router; setup.Build unless a test swaps it.
	Build func(*config.Config) (*router.Router, func(), error)
	// Save writes the config; config.(*Config).Save unless a test swaps it.
	Save func(*config.Config) error
	// SaveKey stores an API key; config.SaveKey unless a test swaps it.
	SaveKey func(adapter, key string) error
	// Service controls start-at-login; the service package unless a test swaps it.
	Service ServiceManager
	// Started is when this process started.
	Started time.Time
}

// ServiceManager controls whether Sidecar starts at login.
type ServiceManager interface {
	Installed() bool
	Install() error
	Uninstall() error
}

type osService struct{}

func (osService) Installed() bool  { return service.Installed() }
func (osService) Install() error   { return service.Install() }
func (osService) Uninstall() error { return service.Uninstall() }

// Control serves /sidecar/admin/.
type Control struct {
	o       Options
	mu      sync.Mutex
	cfg     *config.Config
	cleanup func()
}

// New returns a Control for a running server.
func New(o Options) *Control {
	if o.Build == nil {
		o.Build = setup.Build
	}
	if o.Save == nil {
		o.Save = func(c *config.Config) error { return c.Save() }
	}
	if o.SaveKey == nil {
		o.SaveKey = config.SaveKey
	}
	if o.Service == nil {
		o.Service = osService{}
	}
	if o.Started.IsZero() {
		o.Started = time.Now()
	}
	return &Control{o: o, cfg: o.Config, cleanup: o.Cleanup}
}

// Close releases the current router's resources.
func (c *Control) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cleanup != nil {
		c.cleanup()
		c.cleanup = nil
	}
}

// Handler returns the settings API. The server's guard has already checked
// the token.
func (c *Control) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /sidecar/admin/config", c.getConfig)
	m.HandleFunc("GET /sidecar/admin/detect", c.detect)
	m.HandleFunc("PUT /sidecar/admin/adapters/{name}", c.putAdapter)
	m.HandleFunc("DELETE /sidecar/admin/adapters/{name}", c.deleteAdapter)
	m.HandleFunc("POST /sidecar/admin/adapters/{name}/test", c.testAdapter)
	m.HandleFunc("PUT /sidecar/admin/presets/{name}", c.putPreset)
	m.HandleFunc("DELETE /sidecar/admin/presets/{name}", c.deletePreset)
	m.HandleFunc("PUT /sidecar/admin/settings", c.putSettings)
	m.HandleFunc("GET /sidecar/admin/usage", c.usage)
	m.HandleFunc("GET /sidecar/admin/logs", c.logs)
	m.HandleFunc("POST /sidecar/admin/cache/clear", c.clearCache)
	m.HandleFunc("POST /sidecar/admin/token/rotate", c.rotateToken)
	m.HandleFunc("GET /sidecar/admin/service", c.getService)
	m.HandleFunc("PUT /sidecar/admin/service", c.putService)
	m.HandleFunc("POST /sidecar/admin/tools/{name}/{action}", c.toolAction)
	m.HandleFunc("POST /sidecar/admin/restart", c.restart)
	m.HandleFunc("POST /sidecar/admin/shutdown", c.shutdown)
	return m
}

// ---- config ----

type adapterView struct {
	Name             string `json:"name"`
	Type             string `json:"type"`
	Path             string `json:"path,omitempty"`
	BaseURL          string `json:"base_url,omitempty"`
	Key              string `json:"key,omitempty"` // "keychain" or "env:NAME", never the key
	Concurrency      int    `json:"concurrency"`
	Warm             int    `json:"warm,omitempty"`
	IgnoreUserConfig bool   `json:"ignore_user_config,omitempty"`
	NativeSchema     *bool  `json:"native_schema,omitempty"`
	Default          bool   `json:"default"`
}

type presetView struct {
	Name       string `json:"name"`
	Model      string `json:"model"`
	System     string `json:"system,omitempty"`
	Schema     string `json:"schema,omitempty"`
	SchemaFile string `json:"schema_file,omitempty"`
	Retries    *int   `json:"retries,omitempty"`
}

func (c *Control) getConfig(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	cfg := c.cfg
	c.mu.Unlock()
	path, _ := config.Path()
	var adapters []adapterView
	for _, n := range sortedKeys(cfg.Adapters) {
		a := cfg.Adapters[n]
		conc := a.Concurrency
		if conc <= 0 {
			conc = setup.DefaultConcurrency(a.Type)
		}
		adapters = append(adapters, adapterView{Name: n, Type: a.Type, Path: a.Path, BaseURL: a.BaseURL, Key: a.Key,
			Concurrency: conc, Warm: a.Warm, IgnoreUserConfig: a.IgnoreUserConfig, NativeSchema: a.NativeSchema,
			Default: n == cfg.DefaultAdapter})
	}
	var presets []presetView
	for _, n := range sortedKeys(cfg.Presets) {
		p := cfg.Presets[n]
		presets = append(presets, presetView{Name: n, Model: p.Model, System: p.System, Schema: p.Schema, SchemaFile: p.SchemaFile, Retries: p.Retries})
	}
	ttl := cfg.Cache.TTL
	if ttl == "" {
		ttl = "168h"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":         api.Version,
		"listen":          cfg.Listen,
		"default_adapter": cfg.DefaultAdapter,
		"cache_ttl":       ttl,
		"adapters":        nonNil(adapters),
		"presets":         nonNil(presets),
		"config_path":     path,
		"data_dir":        c.o.Dir,
		"log_file":        c.o.LogFile,
		"as_service":      c.o.AsService,
		"uptime_s":        int(time.Since(c.o.Started).Seconds()),
	})
}

// apply validates next, builds it and only then saves it and swaps it in,
// so a bad change leaves Sidecar running as it was.
func (c *Control) apply(next *config.Config) error {
	if err := next.Validate(); err != nil {
		return err
	}
	r, cleanup, err := c.o.Build(next)
	if err != nil {
		return err
	}
	if err := c.o.Save(next); err != nil {
		if cleanup != nil {
			cleanup()
		}
		return fmt.Errorf("couldn't save the config: %w", err)
	}
	c.o.Server.SetRouter(r)
	old := c.cleanup
	c.cfg, c.cleanup = next, cleanup
	if old != nil {
		// Let requests already running on the old router finish first.
		go func() { time.Sleep(2 * time.Minute); old() }()
	}
	return nil
}

func clone(c *config.Config) *config.Config {
	n := *c
	n.Adapters = make(map[string]config.AdapterConfig, len(c.Adapters))
	for k, v := range c.Adapters {
		n.Adapters[k] = v
	}
	n.Presets = make(map[string]config.PresetConfig, len(c.Presets))
	for k, v := range c.Presets {
		n.Presets[k] = v
	}
	return &n
}

var validName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

type adapterBody struct {
	Type             string `json:"type"`
	Path             string `json:"path"`
	BaseURL          string `json:"base_url"`
	APIKey           string `json:"api_key"` // saved to the keychain, never to the file
	KeyEnv           string `json:"key_env"` // or read from this environment variable
	RemoveKey        bool   `json:"remove_key"`
	Concurrency      int    `json:"concurrency"`
	Warm             int    `json:"warm"`
	IgnoreUserConfig bool   `json:"ignore_user_config"`
	NativeSchema     *bool  `json:"native_schema"`
	AcceptTerms      bool   `json:"accept_terms"`
	MakeDefault      bool   `json:"make_default"`
}

func (c *Control) putAdapter(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !validName.MatchString(name) || name == "preset" {
		fail(w, http.StatusBadRequest, "Use 1 to 32 letters, digits, - or _ for the name (and not \"preset\").")
		return
	}
	var b adapterBody
	if !decode(w, r, &b) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	next := clone(c.cfg)
	old, exists := next.Adapters[name]
	a := old
	if !exists {
		a = config.AdapterConfig{}
	}
	if b.Type != "" {
		a.Type = b.Type
	}
	switch a.Type {
	case "claude-code", "codex":
		if !exists && !b.AcceptTerms {
			rule := setup.AnthropicRule
			if a.Type == "codex" {
				rule = setup.OpenAIRule
			}
			fail(w, http.StatusBadRequest, "Please read and accept this first:\n"+strings.TrimSpace(rule))
			return
		}
		if b.Path != "" {
			a.Path = b.Path
		}
		if a.Path == "" {
			bin := "claude"
			if a.Type == "codex" {
				bin = "codex"
			}
			p, ok := prereq.Find(bin)
			if !ok {
				fail(w, http.StatusBadRequest, fmt.Sprintf("%s isn't installed on this computer, or Sidecar can't find it. Install it, or give its full path.", bin))
				return
			}
			a.Path = p
		}
		a.Warm = b.Warm
		a.IgnoreUserConfig = b.IgnoreUserConfig
	case "openai-compatible":
		if b.BaseURL != "" {
			a.BaseURL = strings.TrimRight(strings.TrimSpace(b.BaseURL), "/")
		}
		if a.BaseURL == "" {
			fail(w, http.StatusBadRequest, "Add the server's base URL, usually ending in /v1.")
			return
		}
		a.NativeSchema = b.NativeSchema
		switch {
		case b.RemoveKey:
			a.Key = ""
		case strings.TrimSpace(b.APIKey) != "":
			if err := c.o.SaveKey(name, strings.TrimSpace(b.APIKey)); err != nil {
				fail(w, http.StatusBadRequest, "Couldn't save the key in your system keychain ("+err.Error()+"). Use an environment variable instead.")
				return
			}
			a.Key = "keychain"
		case strings.TrimSpace(b.KeyEnv) != "":
			a.Key = "env:" + strings.TrimSpace(b.KeyEnv)
		}
	default:
		fail(w, http.StatusBadRequest, "Pick a type: claude-code, codex or openai-compatible.")
		return
	}
	if b.Concurrency > 0 {
		a.Concurrency = b.Concurrency
	}
	next.Adapters[name] = a
	if b.MakeDefault || next.DefaultAdapter == "" {
		next.DefaultAdapter = name
	}
	if err := c.apply(next); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *Control) deleteAdapter(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	c.mu.Lock()
	defer c.mu.Unlock()
	next := clone(c.cfg)
	if _, ok := next.Adapters[name]; !ok {
		fail(w, http.StatusNotFound, fmt.Sprintf("There's no provider named %q.", name))
		return
	}
	for pn, p := range next.Presets {
		if strings.HasPrefix(p.Model, name+"/") {
			fail(w, http.StatusConflict, fmt.Sprintf("The preset %q uses %s. Change or delete that preset first.", pn, name))
			return
		}
	}
	delete(next.Adapters, name)
	if next.DefaultAdapter == name {
		next.DefaultAdapter = ""
		if ks := sortedKeys(next.Adapters); len(ks) > 0 {
			next.DefaultAdapter = ks[0]
		}
	}
	if err := c.apply(next); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *Control) testAdapter(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	c.mu.Lock()
	ac, ok := c.cfg.Adapters[name]
	c.mu.Unlock()
	a := c.o.Server.CurrentRouter().Adapter(name)
	if !ok || a == nil {
		fail(w, http.StatusNotFound, fmt.Sprintf("There's no provider named %q.", name))
		return
	}
	res := setup.QuickTest(a, ac.Type)
	writeJSON(w, http.StatusOK, map[string]any{"ok": strings.HasPrefix(res, "OK"), "result": res})
}

type presetBody struct {
	Model   string `json:"model"`
	System  string `json:"system"`
	Schema  string `json:"schema"`
	Retries *int   `json:"retries"`
}

func (c *Control) putPreset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !validName.MatchString(name) {
		fail(w, http.StatusBadRequest, "Use 1 to 32 letters, digits, - or _ for the name.")
		return
	}
	var b presetBody
	if !decode(w, r, &b) {
		return
	}
	if strings.TrimSpace(b.Model) == "" {
		fail(w, http.StatusBadRequest, "Pick the model this preset uses.")
		return
	}
	if s := strings.TrimSpace(b.Schema); s != "" && !json.Valid([]byte(s)) {
		fail(w, http.StatusBadRequest, "The schema isn't valid JSON.")
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	next := clone(c.cfg)
	p := next.Presets[name]
	p.Model, p.System, p.Schema, p.Retries = strings.TrimSpace(b.Model), b.System, strings.TrimSpace(b.Schema), b.Retries
	if p.Schema != "" {
		p.SchemaFile = ""
	}
	next.Presets[name] = p
	if err := c.apply(next); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *Control) deletePreset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	c.mu.Lock()
	defer c.mu.Unlock()
	next := clone(c.cfg)
	if _, ok := next.Presets[name]; !ok {
		fail(w, http.StatusNotFound, fmt.Sprintf("There's no preset named %q.", name))
		return
	}
	delete(next.Presets, name)
	if err := c.apply(next); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type settingsBody struct {
	DefaultAdapter *string `json:"default_adapter"`
	CacheTTL       *string `json:"cache_ttl"`
}

func (c *Control) putSettings(w http.ResponseWriter, r *http.Request) {
	var b settingsBody
	if !decode(w, r, &b) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	next := clone(c.cfg)
	restart := false
	if b.DefaultAdapter != nil {
		next.DefaultAdapter = *b.DefaultAdapter
	}
	if b.CacheTTL != nil && *b.CacheTTL != next.Cache.TTL {
		if _, err := time.ParseDuration(*b.CacheTTL); err != nil {
			fail(w, http.StatusBadRequest, "Write the time like 168h, 24h or 30m.")
			return
		}
		next.Cache.TTL = *b.CacheTTL
		restart = true
	}
	if err := c.apply(next); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restart_needed": restart})
}

// ---- detect ----

type cliInfo struct {
	Found    bool   `json:"found"`
	Path     string `json:"path,omitempty"`
	SignedIn bool   `json:"signed_in"`
	Added    bool   `json:"added"`
	Terms    string `json:"terms"`
	SignIn   string `json:"sign_in"`
	Install  string `json:"install"`
	Docs     string `json:"docs"`
}

func (c *Control) detect(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	cfg := c.cfg
	c.mu.Unlock()
	added := func(typ string) bool {
		for _, a := range cfg.Adapters {
			if a.Type == typ {
				return true
			}
		}
		return false
	}
	find := func(bin, typ, terms string) cliInfo {
		t, _ := prereq.Get(bin)
		ci := cliInfo{Added: added(typ), Terms: strings.TrimSpace(terms), SignIn: t.SignInCommand(), Install: t.InstallCommand(), Docs: t.Docs}
		if p, ok := prereq.Find(bin); ok {
			ci.Found, ci.Path = true, p
			ci.SignedIn = setup.SignedIn(p, bin)
		}
		return ci
	}
	var wg sync.WaitGroup
	var claude, codex cliInfo
	var ollama, lmstudio bool
	wg.Add(4)
	go func() {
		defer wg.Done()
		claude = find("claude", "claude-code", setup.AnthropicRule)
	}()
	go func() {
		defer wg.Done()
		codex = find("codex", "codex", setup.OpenAIRule)
	}()
	go func() { defer wg.Done(); ollama = setup.Reachable("http://127.0.0.1:11434/v1/models") }()
	go func() { defer wg.Done(); lmstudio = setup.Reachable("http://127.0.0.1:1234/v1/models") }()
	wg.Wait()
	writeJSON(w, http.StatusOK, map[string]any{
		"claude_code": claude,
		"codex":       codex,
		"ollama":      map[string]any{"found": ollama, "base_url": "http://127.0.0.1:11434/v1"},
		"lmstudio":    map[string]any{"found": lmstudio, "base_url": "http://127.0.0.1:1234/v1"},
	})
}

// toolAction opens a terminal window that runs Claude Code's or Codex's own
// installer or sign-in. Only these fixed, official commands can run, and the
// person sees and answers them in that window. Sidecar never touches the login.
func (c *Control) toolAction(w http.ResponseWriter, r *http.Request) {
	t, ok := prereq.Get(r.PathValue("name"))
	if !ok {
		fail(w, http.StatusNotFound, "Sidecar can only help install Claude Code (claude) or Codex (codex).")
		return
	}
	var err error
	var show string
	switch r.PathValue("action") {
	case "install":
		show = t.InstallCommand()
		err = openInstall(t)
	case "signin":
		show = t.SignInCommand()
		err = openSignIn(t, "")
	default:
		fail(w, http.StatusNotFound, "Unknown action. Use install or signin.")
		return
	}
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"opened": false, "command": show, "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"opened": true, "command": show})
}

// Swapped out in tests, so they don't open windows.
var (
	openInstall = prereq.OpenInstall
	openSignIn  = prereq.OpenSignIn
)

// ---- usage, logs, cache, token ----

func (c *Control) usage(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days <= 0 || days > 365 {
		days = 7
	}
	rows, err := usage.Summarize(c.o.Dir, time.Now().AddDate(0, 0, -days))
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	type row struct {
		Adapter      string `json:"adapter"`
		Requests     int    `json:"requests"`
		Errors       int    `json:"errors"`
		CacheHits    int    `json:"cache_hits"`
		InputTokens  int    `json:"input_tokens"`
		OutputTokens int    `json:"output_tokens"`
		AvgMillis    int64  `json:"avg_ms"`
	}
	out := []row{}
	for _, r := range rows {
		avg := int64(0)
		if r.Requests > 0 {
			avg = r.TotalMillis / int64(r.Requests)
		}
		out = append(out, row{r.Adapter, r.Requests, r.Errors, r.CacheHits, r.InputTokens, r.OutputTokens, avg})
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": days, "rows": out})
}

func (c *Control) logs(w http.ResponseWriter, r *http.Request) {
	if c.o.LogFile == "" {
		writeJSON(w, http.StatusOK, map[string]any{"lines": []string{}, "note": "Sidecar is running in a terminal, so its log is shown there."})
		return
	}
	f, err := os.Open(c.o.LogFile)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"lines": []string{}, "file": c.o.LogFile})
		return
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, sc.Text())
		if len(lines) > 400 {
			lines = lines[len(lines)-300:]
		}
	}
	if len(lines) > 300 {
		lines = lines[len(lines)-300:]
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": nonNil(lines), "file": c.o.LogFile})
}

func (c *Control) clearCache(w http.ResponseWriter, r *http.Request) {
	if c.o.Server.Cache == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if err := c.o.Server.Cache.Clear(); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *Control) rotateToken(w http.ResponseWriter, r *http.Request) {
	t, err := config.RotateToken()
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	c.o.Server.SetToken(t)
	writeJSON(w, http.StatusOK, map[string]any{"token": t})
}

// ---- start at login, restart, stop ----

func (c *Control) getService(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"enabled": c.o.Service.Installed(), "running_as_service": c.o.AsService})
}

func (c *Control) putService(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Enabled bool `json:"enabled"`
	}
	if !decode(w, r, &b) {
		return
	}
	installed := c.o.Service.Installed()
	switch {
	case b.Enabled && installed && c.o.AsService:
		writeJSON(w, http.StatusOK, map[string]any{"enabled": true})
	case b.Enabled:
		// The login service starts a copy that waits for this port, then this
		// copy steps aside so the service takes over.
		if err := c.o.Service.Install(); err != nil {
			fail(w, http.StatusInternalServerError, "Couldn't set Sidecar to start at login: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "handover": true})
		c.later(c.o.Shutdown)
	case !b.Enabled && c.o.AsService:
		// Removing the service stops this copy, so start a background copy
		// first; it waits for the port and keeps Sidecar running.
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false, "handover": true})
		c.later(func() {
			if c.o.StartDetached != nil {
				c.o.StartDetached()
			}
			c.o.Service.Uninstall()
		})
	default:
		if installed {
			if err := c.o.Service.Uninstall(); err != nil {
				fail(w, http.StatusInternalServerError, "Couldn't turn off start at login: "+err.Error())
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
	}
}

func (c *Control) restart(w http.ResponseWriter, r *http.Request) {
	if c.o.StartDetached == nil {
		fail(w, http.StatusNotImplemented, "This copy of Sidecar can't restart itself.")
		return
	}
	if err := c.o.StartDetached(); err != nil {
		fail(w, http.StatusInternalServerError, "Couldn't start a new copy: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	c.later(c.o.Shutdown)
}

func (c *Control) shutdown(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	c.later(c.o.Shutdown)
}

// later runs f just after the response has gone out.
func (c *Control) later(f func()) {
	if f == nil {
		return
	}
	go func() { time.Sleep(400 * time.Millisecond); f() }()
}

// ---- helpers ----

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(v); err != nil && !errors.Is(err, context.Canceled) && err.Error() != "EOF" {
		fail(w, http.StatusBadRequest, "The request isn't valid JSON: "+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"type": "error", "error": map[string]any{"type": "invalid_request_error", "message": msg}})
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
