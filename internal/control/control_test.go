package control

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AK11105/sidecar/internal/api"
	"github.com/AK11105/sidecar/internal/app"
	"github.com/AK11105/sidecar/internal/config"
	"github.com/AK11105/sidecar/internal/prereq"
	"github.com/AK11105/sidecar/internal/setup"
	"github.com/zalando/go-keyring"
)

type fakeService struct {
	mu        sync.Mutex
	installed bool
	calls     []string
}

func (f *fakeService) Installed() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.installed }
func (f *fakeService) Install() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.installed = true
	f.calls = append(f.calls, "install")
	return nil
}
func (f *fakeService) Uninstall() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.installed = false
	f.calls = append(f.calls, "uninstall")
	return nil
}

type rig struct {
	url      string
	token    string
	saved    *config.Config
	keys     map[string]string
	svc      *fakeService
	stopped  chan struct{}
	detached chan struct{}
}

func newRig(t *testing.T, asService bool) *rig {
	t.Helper()
	t.Setenv("SIDECAR_HOME", t.TempDir())
	keyring.MockInit()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			w.Write([]byte(`{"data":[{"id":"m1"}]}`))
			return
		}
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"OK"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`))
	}))
	t.Cleanup(upstream.Close)
	cfg := &config.Config{Listen: "127.0.0.1:0", DefaultAdapter: "up",
		Adapters: map[string]config.AdapterConfig{"up": {Type: "openai-compatible", BaseURL: upstream.URL + "/v1"}},
		Presets:  map[string]config.PresetConfig{}}
	r, cleanup, err := setup.Build(cfg)
	if err != nil {
		t.Fatal(err)
	}
	rg := &rig{token: "sc-test", keys: map[string]string{}, svc: &fakeService{installed: asService},
		stopped: make(chan struct{}, 1), detached: make(chan struct{}, 1)}
	srv := &api.Server{Router: r, Token: rg.token, App: app.Handler()}
	ctl := New(Options{Server: srv, Config: cfg, Cleanup: cleanup, Dir: t.TempDir(), AsService: asService,
		Save:          func(c *config.Config) error { rg.saved = c; return nil },
		Service:       rg.svc,
		Shutdown:      func() { rg.stopped <- struct{}{} },
		StartDetached: func() error { rg.detached <- struct{}{}; return nil },
	})
	t.Cleanup(ctl.Close)
	srv.Admin = ctl.Handler()
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	rg.url = hs.URL
	return rg
}

func (rg *rig) do(t *testing.T, method, path, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, rg.url+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+rg.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var v map[string]any
	json.NewDecoder(resp.Body).Decode(&v)
	return resp.StatusCode, v
}

func errMsg(v map[string]any) string {
	if e, ok := v["error"].(map[string]any); ok {
		s, _ := e["message"].(string)
		return s
	}
	return ""
}

func TestAddProviderAppliesWithoutRestart(t *testing.T) {
	rg := newRig(t, false)
	code, v := rg.do(t, "PUT", "/sidecar/admin/adapters/second", `{"type":"openai-compatible","base_url":"`+rg.url+`/nowhere/v1/","api_key":"sk-secret"}`)
	if code != 200 {
		t.Fatalf("add: %d %v", code, v)
	}
	if k, _ := keyring.Get(config.KeyringService, "second"); k != "sk-secret" {
		t.Fatal("key not sent to the keychain")
	}
	a := rg.saved.Adapters["second"]
	if a.Key != "keychain" || strings.Contains(a.BaseURL, "sk-") || strings.HasSuffix(a.BaseURL, "/") {
		t.Fatalf("saved adapter %+v", a)
	}
	_, cfg := rg.do(t, "GET", "/sidecar/admin/config", "")
	if !strings.Contains(mustJSON(cfg), `"name":"second"`) || strings.Contains(mustJSON(cfg), "sk-secret") {
		t.Fatalf("config view %s", mustJSON(cfg))
	}
	// The running server routes to it at once.
	_, models := rg.do(t, "GET", "/v1/models", "")
	if !strings.Contains(mustJSON(models), "up/m1") {
		t.Fatalf("models %s", mustJSON(models))
	}
}

func TestBadChangeLeavesConfigAlone(t *testing.T) {
	rg := newRig(t, false)
	code, v := rg.do(t, "PUT", "/sidecar/admin/adapters/x", `{"type":"openai-compatible","base_url":"http://127.0.0.1:1/v1","key_env":"SIDECAR_TEST_MISSING_KEY"}`)
	if code != 400 || !strings.Contains(errMsg(v), "SIDECAR_TEST_MISSING_KEY") {
		t.Fatalf("%d %v", code, v)
	}
	if rg.saved != nil {
		t.Fatal("a failed change was saved")
	}
	for _, body := range []string{`{"type":"nope"}`, `{"type":"openai-compatible"}`} {
		if code, _ := rg.do(t, "PUT", "/sidecar/admin/adapters/y", body); code != 400 {
			t.Fatalf("%s: %d", body, code)
		}
	}
	if code, _ := rg.do(t, "PUT", "/sidecar/admin/adapters/preset", `{"type":"openai-compatible","base_url":"http://x/v1"}`); code != 400 {
		t.Fatal("reserved name accepted")
	}
}

func TestCLIProvidersNeedTermsAccepted(t *testing.T) {
	rg := newRig(t, false)
	code, v := rg.do(t, "PUT", "/sidecar/admin/adapters/cc", `{"type":"claude-code","path":"/bin/true"}`)
	if code != 400 || !strings.Contains(errMsg(v), "accept") {
		t.Fatalf("%d %v", code, v)
	}
}

func TestPresetsAndDeleteGuard(t *testing.T) {
	rg := newRig(t, false)
	if code, v := rg.do(t, "PUT", "/sidecar/admin/presets/p1", `{"model":"up/m1","schema":"{not json"}`); code != 400 {
		t.Fatalf("bad schema: %d %v", code, v)
	}
	if code, v := rg.do(t, "PUT", "/sidecar/admin/presets/p1", `{"model":"up/m1","system":"Be brief.","schema":"{\"type\":\"string\"}"}`); code != 200 {
		t.Fatalf("preset: %d %v", code, v)
	}
	code, v := rg.do(t, "DELETE", "/sidecar/admin/adapters/up", "")
	if code != 409 || !strings.Contains(errMsg(v), "p1") {
		t.Fatalf("deleting a provider a preset uses: %d %v", code, v)
	}
	if code, _ := rg.do(t, "DELETE", "/sidecar/admin/presets/p1", ""); code != 200 {
		t.Fatal("delete preset")
	}
	if code, _ := rg.do(t, "DELETE", "/sidecar/admin/adapters/up", ""); code != 200 {
		t.Fatal("delete adapter")
	}
	if rg.saved.DefaultAdapter != "" {
		t.Fatalf("default still %q", rg.saved.DefaultAdapter)
	}
}

func TestTokenRotationTakesEffect(t *testing.T) {
	rg := newRig(t, false)
	_, v := rg.do(t, "POST", "/sidecar/admin/token/rotate", "")
	nt, _ := v["token"].(string)
	if !strings.HasPrefix(nt, "sc-") {
		t.Fatalf("%v", v)
	}
	if code, _ := rg.do(t, "GET", "/sidecar/admin/config", ""); code != 401 {
		t.Fatal("old token still works")
	}
	rg.token = nt
	if code, _ := rg.do(t, "GET", "/sidecar/admin/config", ""); code != 200 {
		t.Fatal("new token refused")
	}
}

func TestServiceHandover(t *testing.T) {
	rg := newRig(t, false)
	_, v := rg.do(t, "PUT", "/sidecar/admin/service", `{"enabled":true}`)
	if v["handover"] != true || !rg.svc.Installed() {
		t.Fatalf("%v", v)
	}
	select {
	case <-rg.stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("this copy didn't step aside for the login copy")
	}

	rg = newRig(t, true)
	_, v = rg.do(t, "PUT", "/sidecar/admin/service", `{"enabled":false}`)
	if v["handover"] != true {
		t.Fatalf("%v", v)
	}
	select {
	case <-rg.detached:
	case <-time.After(3 * time.Second):
		t.Fatal("no background copy started before the service was removed")
	}
	time.Sleep(100 * time.Millisecond)
	if rg.svc.Installed() {
		t.Fatal("service still installed")
	}
}

func TestAdminNeedsToken(t *testing.T) {
	rg := newRig(t, false)
	resp, err := http.Get(rg.url + "/sidecar/admin/config")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("got %d", resp.StatusCode)
	}
}

func mustJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestToolActionsOpenTheOfficialCommands(t *testing.T) {
	rg := newRig(t, false)
	var got []string
	oi, osi := openInstall, openSignIn
	t.Cleanup(func() { openInstall, openSignIn = oi, osi })
	openInstall = func(tl prereq.Tool) error { got = append(got, "install "+tl.Name); return nil }
	openSignIn = func(tl prereq.Tool, _ string) error {
		got = append(got, "signin "+tl.Name)
		return prereq.ErrNoTerminal
	}

	code, v := rg.do(t, "POST", "/sidecar/admin/tools/claude/install", "")
	if code != 200 || v["opened"] != true || !strings.Contains(v["command"].(string), "claude.ai/install") {
		t.Fatalf("install: %d %v", code, v)
	}
	code, v = rg.do(t, "POST", "/sidecar/admin/tools/codex/signin", "")
	if code != 200 || v["opened"] != false || v["command"] != "codex login" {
		t.Fatalf("signin without a terminal should hand back the command: %d %v", code, v)
	}
	if code, _ := rg.do(t, "POST", "/sidecar/admin/tools/rm/install", ""); code != 404 {
		t.Fatalf("unknown tool: %d", code)
	}
	if code, _ := rg.do(t, "POST", "/sidecar/admin/tools/claude/uninstall", ""); code != 404 {
		t.Fatalf("unknown action: %d", code)
	}
	if strings.Join(got, ",") != "install claude,signin codex" {
		t.Fatalf("calls: %v", got)
	}
}
