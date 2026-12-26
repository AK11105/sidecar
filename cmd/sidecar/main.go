// Command sidecar runs the Sidecar gateway and its tools.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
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
	"github.com/AK11105/sidecar/internal/cache"
	"github.com/AK11105/sidecar/internal/config"
	"github.com/AK11105/sidecar/internal/service"
	"github.com/AK11105/sidecar/internal/session"
	"github.com/AK11105/sidecar/internal/setup"
	"github.com/AK11105/sidecar/internal/usage"
)

const usageText = `Sidecar: one local API in front of your AI plans and models.

Getting started:
  sidecar setup                  connect your providers (run this first)
  sidecar serve                  start the gateway on 127.0.0.1:8788
  sidecar examples               copy-paste code for curl, Python and JavaScript

Everyday:
  sidecar status                 is it running, and is anything paused?
  sidecar usage [--days N]       requests and tokens per provider
  sidecar sessions [delete NAME] list or end saved conversations
  sidecar cache clear            delete saved answers
  sidecar token [rotate]         show or replace the local token

Running it for you:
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
	c, err := config.Load()
	if err == nil && len(c.Adapters) == 0 {
		fmt.Print("Sidecar isn't set up yet. Start with:\n\n  sidecar setup\n\n")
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
	fs.Parse(args)

	if *logFile != "" {
		if err := os.MkdirAll(filepath.Dir(*logFile), 0o700); err != nil {
			return err
		}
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
	if len(c.Adapters) == 0 {
		return errors.New("no providers are set up yet; run `sidecar setup` first")
	}
	r, cleanup, err := setup.Build(c)
	if err != nil {
		return err
	}
	defer cleanup()
	tok, err := config.Token()
	if err != nil {
		return err
	}
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	ttl, err := c.CacheTTL()
	if err != nil {
		return err
	}
	srv := &api.Server{Router: r, Token: tok, Usage: usage.Open(dir), AllowAnyHost: !local,
		Sessions: session.Open(dir), Cache: cache.Open(dir, ttl)}
	ln, err := net.Listen("tcp", c.Listen)
	if err != nil {
		if strings.Contains(err.Error(), "address already in use") || strings.Contains(err.Error(), "Only one usage") {
			return fmt.Errorf("%s is already in use. Is Sidecar already running? Check with `sidecar status`", c.Listen)
		}
		return err
	}
	hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		hs.Shutdown(sctx)
	}()
	log.Printf("Sidecar %s is listening on http://%s", api.Version, c.Listen)
	log.Printf("Providers: %s (default: %s). Press Ctrl+C to stop.", strings.Join(r.Adapters(), ", "), orNone(c.DefaultAdapter))
	if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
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
		return nil, fmt.Errorf("Sidecar isn't answering at %s. Start it with `sidecar serve` or `sidecar service install`", base)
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
		c, err := config.Load()
		if err != nil {
			return err
		}
		if len(c.Adapters) == 0 {
			return errors.New("set up a provider first with `sidecar setup`")
		}
		dir, err := config.Dir()
		if err != nil {
			return err
		}
		logFile := filepath.Join(dir, "sidecar.log")
		if err := service.Install(logFile); err != nil {
			return err
		}
		fmt.Printf("Sidecar will now start when you log in, and is starting now.\nLogs: %s\nCheck it with `sidecar status`.\n", logFile)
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
