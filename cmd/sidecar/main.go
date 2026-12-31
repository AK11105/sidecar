// Command sidecar runs the Sidecar gateway and its tools.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/AK11105/sidecar/internal/selfpath"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/AK11105/sidecar/internal/api"
	"github.com/AK11105/sidecar/internal/app"
	"github.com/AK11105/sidecar/internal/cache"
	"github.com/AK11105/sidecar/internal/config"
	"github.com/AK11105/sidecar/internal/control"
	"github.com/AK11105/sidecar/internal/service"
	"github.com/AK11105/sidecar/internal/session"
	"github.com/AK11105/sidecar/internal/setup"
	"github.com/AK11105/sidecar/internal/shortcut"
	"github.com/AK11105/sidecar/internal/usage"
)

const usageText = `Sidecar: one local API in front of your AI plans and models.

Getting started:
  sidecar app                    open the Sidecar app (starts Sidecar in the background)
  sidecar app --browser          open the app in your browser instead of its own window
  sidecar setup                  connect your providers in the terminal instead
  sidecar examples               copy-paste code for curl, Python and JavaScript

Running it:
  sidecar start                  start in the background; no terminal needed
  sidecar stop                   stop the background copy
  sidecar serve                  run in this terminal instead (Ctrl+C stops it)

Everyday:
  sidecar status                 is it running, and is anything paused?
  sidecar usage [--days N]       requests and tokens per provider
  sidecar sessions [delete NAME] list or end saved conversations
  sidecar cache clear            delete saved answers
  sidecar token [rotate]         show or replace the local token

Running it for you:
  sidecar shortcut install       add Sidecar to your Start menu, Applications or app menu
  sidecar service install        start Sidecar when you log in
  sidecar service restart        restart it after you change the config
  sidecar service uninstall      stop doing that

Checking:
  sidecar doctor [--live]        check the config and each provider
  sidecar selftest [--model M]   ten live checks against a running Sidecar
  sidecar version
`

func main() {
	if len(os.Args) < 2 {
		noArgs()
		return
	}
	var err error
	args := os.Args[2:]
	switch os.Args[1] {
	case "serve":
		err = serve(args)
	case "start":
		err = startCmd()
	case "stop":
		err = stopCmd()
	case "app", "ui", "open":
		err = appCmd(args)
	case "shortcut":
		err = shortcutCmd(args)
	case "setup":
		err = runSetup()
	case "examples":
		err = examples()
	case "status":
		err = status()
	case "usage":
		err = usageCmd(args)
	case "sessions":
		err = sessionsCmd(args)
	case "doctor":
		fs := flag.NewFlagSet("doctor", flag.ExitOnError)
		live := fs.Bool("live", false, "also send one tiny request to each provider")
		fs.Parse(args)
		err = setup.Doctor(os.Stdout, *live)
	case "selftest":
		err = selftest(args)
	case "service":
		err = serviceCmd(args)
	case "cache":
		if len(args) < 1 || args[0] != "clear" {
			err = errors.New("usage: sidecar cache clear")
			break
		}
		var dir string
		if dir, err = config.Dir(); err == nil {
			if err = cache.Open(dir, 0).Clear(); err == nil {
				fmt.Println("Cache cleared.")
			}
		}
	case "token":
		var t string
		if len(args) > 0 && args[0] == "rotate" {
			t, err = config.RotateToken()
			if err == nil {
				fmt.Fprintln(os.Stderr, "New token made. Restart Sidecar and update your projects.")
			}
		} else {
			t, err = config.Token()
		}
		if err == nil {
			fmt.Println(t)
		}
	case "version", "--version", "-v":
		fmt.Println("sidecar", api.Version)
	case "help", "-h", "--help":
		fmt.Print(usageText)
	default:
		fmt.Fprintf(os.Stderr, "Unknown command %q.\n\n%s", os.Args[1], usageText)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "sidecar:", err)
		os.Exit(1)
	}
}

func noArgs() {
	if launchedFromDesktop() {
		// Double-clicked rather than run in a terminal: open the app.
		if err := appCmd(nil); err != nil {
			fmt.Fprintln(os.Stderr, "sidecar:", err)
			fmt.Fprint(os.Stderr, "\nPress Enter to close.")
			fmt.Scanln()
			os.Exit(1)
		}
		return
	}
	c, err := config.Load()
	if err == nil && len(c.Adapters) == 0 {
		fmt.Print("Sidecar isn't set up yet. Start with:\n\n  sidecar app      set it up in the app\n  sidecar setup    or in this terminal\n\n")
		return
	}
	fmt.Print(usageText)
}

func runSetup() error {
	p := setup.NewPrompter(os.Stdin, os.Stdout)
	res, err := setup.Run(p)
	if err != nil {
		return err
	}
	fmt.Printf("\nYour local API:\n  base URL  http://%s\n  token     %s\n\n", res.Config.Listen, res.Token)
	if p.Yes("Start Sidecar now and whenever you log in", true) {
		if err := serviceCmd([]string{"install"}); err != nil {
			fmt.Fprintf(os.Stderr, "Couldn't set that up: %v\nYou can run `sidecar serve` instead.\n", err)
		} else {
			fmt.Println("\nNext: `sidecar examples` shows code to paste into your project.")
			return nil
		}
	}
	fmt.Println("\nNext:")
	fmt.Println("  sidecar serve               start it in this window")
	fmt.Println("  sidecar examples            then copy an example into your project")
	return nil
}

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	listen := fs.String("listen", "", "address to listen on (default from config, 127.0.0.1:8788)")
	allowRemote := fs.Bool("allow-remote", false, "allow listening on an address other than localhost")
	logFile := fs.String("log-file", "", "write logs to this file instead of the terminal")
	background := fs.Bool("background", false, "run without a terminal: log to the config folder and wait for the port if another copy is handing over")
	asService := fs.Bool("as-service", false, "like --background, for the copy started at login")
	fs.Parse(args)

	dir, err := config.Dir()
	if err != nil {
		return err
	}
	waitForPort := *background || *asService
	if waitForPort && *logFile == "" {
		*logFile = filepath.Join(dir, "sidecar.log")
	}
	if *logFile != "" {
		if err := os.MkdirAll(filepath.Dir(*logFile), 0o700); err != nil {
			return err
		}
		trimLog(*logFile)
		f, err := os.OpenFile(*logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		defer f.Close()
		log.SetOutput(f)
	}
	c, err := config.Load()
	if err != nil {
		return err
	}
	if *listen != "" {
		c.Listen = *listen
	}
	host, _, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return fmt.Errorf("listen address %q is not host:port: %w", c.Listen, err)
	}
	ip := net.ParseIP(host)
	local := host == "localhost" || (ip != nil && ip.IsLoopback())
	if !local && !*allowRemote {
		return fmt.Errorf("refusing to listen on %s: Sidecar is for this computer only (pass --allow-remote if you really mean it)", c.Listen)
	}
	if !local {
		log.Printf("warning: listening on %s; anyone who can reach it and has the token can use your plans", c.Listen)
	}
	r, cleanup, err := setup.Build(c)
	if err != nil {
		return err
	}
	tok, err := config.Token()
	if err != nil {
		cleanup()
		return err
	}
	ttl, err := c.CacheTTL()
	if err != nil {
		cleanup()
		return err
	}
	srv := &api.Server{Router: r, Token: tok, Usage: usage.Open(dir), AllowAnyHost: !local,
		Sessions: session.Open(dir), Cache: cache.Open(dir, ttl), App: app.Handler()}

	ln, err := listenWait(c.Listen, waitForPort)
	if err != nil {
		cleanup()
		return err
	}
	hs := &http.Server{Handler: nil, ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctl := control.New(control.Options{
		Server: srv, Config: c, Cleanup: cleanup, Dir: dir, LogFile: *logFile, AsService: *asService,
		Shutdown:      stop,
		StartDetached: func() error { return startBackground() },
	})
	defer ctl.Close()
	srv.Admin = ctl.Handler()
	hs.Handler = srv.Handler()
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		hs.Shutdown(sctx)
	}()
	log.Printf("Sidecar %s is listening on http://%s", api.Version, c.Listen)
	if len(c.Adapters) == 0 {
		log.Printf("No providers yet. Add one in the app (`sidecar app`) or with `sidecar setup`.")
	} else {
		log.Printf("Providers: %s (default: %s).", strings.Join(r.Adapters(), ", "), orNone(c.DefaultAdapter))
	}
	if *logFile == "" {
		log.Printf("The app is at http://%s/app/ (open it with `sidecar app`). Press Ctrl+C to stop.", c.Listen)
	}
	if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Printf("Sidecar stopped.")
	return nil
}

// listenWait listens on addr. With wait set it keeps trying for a while,
// so a new copy can take over from one that is shutting down.
func listenWait(addr string, wait bool) (net.Listener, error) {
	deadline := time.Now().Add(20 * time.Second)
	for {
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			return ln, nil
		}
		inUse := strings.Contains(err.Error(), "address already in use") || strings.Contains(err.Error(), "Only one usage")
		if !inUse {
			return nil, err
		}
		if !wait || time.Now().After(deadline) {
			return nil, fmt.Errorf("%s is already in use. Is Sidecar already running? Check with `sidecar status`", addr)
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// trimLog keeps the log file from growing without end.
func trimLog(p string) {
	if st, err := os.Stat(p); err == nil && st.Size() > 5<<20 {
		os.Rename(p, p+".old")
	}
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// client talks to the running Sidecar.
func client() (base, token string, err error) {
	c, err := config.Load()
	if err != nil {
		return "", "", err
	}
	token, err = config.Token()
	return "http://" + c.Listen, token, err
}

func call(method, path string) (*http.Response, error) {
	base, tok, err := client()
	if err != nil {
		return nil, err
	}
	req, _ := http.NewRequest(method, base+path, nil)
	req.Header.Set("x-api-key", tok)
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("Sidecar isn't running at %s. Start it with `sidecar start`, or open the app with `sidecar app`", base)
	}
	return resp, nil
}

func status() error {
	resp, err := call(http.MethodGet, "/sidecar/status")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var v struct {
		Version  string `json:"version"`
		Uptime   int    `json:"uptime_s"`
		Adapters []struct {
			Name         string     `json:"name"`
			Harness      string     `json:"harness"`
			CoolingUntil *time.Time `json:"cooling_until"`
		} `json:"adapters"`
		Presets  []string `json:"presets"`
		Sessions int      `json:"sessions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return err
	}
	base, _, _ := client()
	fmt.Printf("Sidecar %s is running at %s (up %s)\n\n", v.Version, base, time.Duration(v.Uptime)*time.Second)
	for _, a := range v.Adapters {
		state := "ready"
		if a.CoolingUntil != nil {
			state = "paused after a usage limit until " + a.CoolingUntil.Local().Format("15:04")
		}
		kind := "API"
		if a.Harness == "cli" {
			kind = "CLI"
		}
		fmt.Printf("  %-14s %-4s %s\n", a.Name, kind, state)
	}
	fmt.Printf("\nPresets: %d   Sessions: %d\n", len(v.Presets), v.Sessions)
	return nil
}

func usageCmd(args []string) error {
	fs := flag.NewFlagSet("usage", flag.ExitOnError)
	days := fs.Int("days", 7, "how many days back to count")
	fs.Parse(args)
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	rows, err := usage.Summarize(dir, time.Now().AddDate(0, 0, -*days))
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		fmt.Printf("No requests in the last %d days.\n", *days)
		return nil
	}
	if *days == 1 {
		fmt.Print("Last 24 hours:\n\n")
	} else {
		fmt.Printf("Last %d days:\n\n", *days)
	}
	usage.Print(os.Stdout, rows)
	return nil
}

func sessionsCmd(args []string) error {
	if len(args) >= 2 && args[0] == "delete" {
		resp, err := call(http.MethodDelete, "/sidecar/sessions/"+args[1])
		if err != nil {
			return err
		}
		resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusNoContent:
			fmt.Printf("Session %q ended.\n", args[1])
			return nil
		case http.StatusNotFound:
			return fmt.Errorf("there's no session named %q", args[1])
		}
		return fmt.Errorf("deleting the session failed with status %d", resp.StatusCode)
	}
	resp, err := call(http.MethodGet, "/sidecar/sessions")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var v struct {
		Data []struct {
			Name    string    `json:"name"`
			Adapter string    `json:"adapter"`
			Turns   int       `json:"turns"`
			Updated time.Time `json:"updated"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return err
	}
	if len(v.Data) == 0 {
		fmt.Println("No sessions yet. Add \"session\": \"<name>\" to a request to start one.")
		return nil
	}
	for _, s := range v.Data {
		fmt.Printf("  %-24s %-12s %3d turns   last used %s\n", s.Name, s.Adapter, s.Turns, s.Updated.Local().Format("Jan 2 15:04"))
	}
	return nil
}

func serviceCmd(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: sidecar service install | restart | uninstall")
	}
	switch args[0] {
	case "install":
		if _, err := config.Load(); err != nil {
			return err
		}
		dir, err := config.Dir()
		if err != nil {
			return err
		}
		if running() {
			// The login copy waits for the port; stop this one so it can take over.
			stopRunning()
		}
		if err := service.Install(); err != nil {
			return err
		}
		fmt.Printf("Sidecar will now start when you log in, and is starting now.\nLogs: %s\nOpen the app with `sidecar app`.\n", filepath.Join(dir, "sidecar.log"))
		return nil
	case "restart":
		service.Uninstall()
		return serviceCmd([]string{"install"})
	case "uninstall":
		if err := service.Uninstall(); err != nil {
			return err
		}
		fmt.Println("Sidecar will no longer start when you log in.")
		return nil
	}
	return errors.New("usage: sidecar service install | restart | uninstall")
}

func examples() error {
	base, tok, err := client()
	if err != nil {
		return err
	}
	c, _ := config.Load()
	model := "claude-code/sonnet"
	if c != nil && c.DefaultAdapter != "" && c.DefaultAdapter != "claude-code" {
		model = c.DefaultAdapter + "/<model>"
	}
	w := io.Writer(os.Stdout)
	fmt.Fprintf(w, `Your Sidecar: %[1]s   token: %[2]s

curl
  curl %[1]s/v1/messages -H "x-api-key: %[2]s" -H "content-type: application/json" \
    -d '{"model":"%[3]s","max_tokens":1024,"messages":[{"role":"user","content":"Hello"}]}'

Python, Anthropic SDK (pip install anthropic)
  import anthropic
  client = anthropic.Anthropic(base_url="%[1]s", api_key="%[2]s")
  msg = client.messages.create(model="%[3]s", max_tokens=1024,
                               messages=[{"role": "user", "content": "Hello"}])
  print(msg.content[0].text)

Python, OpenAI SDK (pip install openai)
  from openai import OpenAI
  client = OpenAI(base_url="%[1]s/v1", api_key="%[2]s")
  r = client.chat.completions.create(model="%[3]s",
                                     messages=[{"role": "user", "content": "Hello"}])
  print(r.choices[0].message.content)

JavaScript, Anthropic SDK (npm install @anthropic-ai/sdk)
  import Anthropic from "@anthropic-ai/sdk";
  const client = new Anthropic({ baseURL: "%[1]s", apiKey: "%[2]s" });
  const msg = await client.messages.create({ model: "%[3]s", max_tokens: 1024,
    messages: [{ role: "user", content: "Hello" }] });

JSON in the shape you want (any endpoint; this one returns just the JSON)
  curl %[1]s/sidecar/run -H "x-api-key: %[2]s" -H "content-type: application/json" \
    -d '{"model":"%[3]s","prompt":"Three primary colours","schema":{"type":"array","items":{"type":"string"}}}'

Keep a conversation: add "sidecar": {"session": "my-chat"} (or "session" on /sidecar/run).
Reuse answers:      add "sidecar": {"use_cache": true}   (off unless you ask).
In the SDKs, pass these with extra_body={"sidecar": {...}}.
`, base, tok, model)
	return nil
}

func shortcutCmd(args []string) error {
	if len(args) == 0 || (args[0] != "install" && args[0] != "remove") {
		return errors.New("usage: sidecar shortcut install | remove")
	}
	if args[0] == "remove" {
		if err := shortcut.Remove(); err != nil {
			return err
		}
		fmt.Println("Removed Sidecar from your apps.")
		return nil
	}
	exe, err := selfpath.Exe()
	if err != nil {
		return err
	}
	where, err := shortcut.Install(exe)
	if err != nil {
		return err
	}
	fmt.Printf("Added Sidecar to %s. Opening it starts Sidecar in the background and opens the app.\n", where)
	return nil
}
