// Command sidecar runs the Sidecar gateway and its setup tools.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AK11105/sidecar/internal/api"
	"github.com/AK11105/sidecar/internal/cache"
	"github.com/AK11105/sidecar/internal/config"
	"github.com/AK11105/sidecar/internal/session"
	"github.com/AK11105/sidecar/internal/setup"
	"github.com/AK11105/sidecar/internal/usage"
)

const usageText = `Sidecar: one local API in front of your AI plans and models.

Usage:
  sidecar serve [--listen ADDR] [--allow-remote]   start the gateway
  sidecar setup                                    connect providers
  sidecar doctor [--live]                          check the config and adapters
  sidecar selftest [--model M]                     run live checks against a running Sidecar
  sidecar token [rotate]                           show or replace the local token
  sidecar cache clear                              delete every saved answer
  sidecar version
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve(os.Args[2:])
	case "setup":
		err = setup.Run(setup.NewPrompter(os.Stdin, os.Stdout))
	case "doctor":
		fs := flag.NewFlagSet("doctor", flag.ExitOnError)
		live := fs.Bool("live", false, "also send one tiny request to each adapter")
		fs.Parse(os.Args[2:])
		err = setup.Doctor(os.Stdout, *live)
	case "selftest":
		err = selftest(os.Args[2:])
	case "token":
		var t string
		if len(os.Args) > 2 && os.Args[2] == "rotate" {
			t, err = config.RotateToken()
		} else {
			t, err = config.Token()
		}
		if err == nil {
			fmt.Println(t)
		}
	case "cache":
		if len(os.Args) < 3 || os.Args[2] != "clear" {
			fmt.Fprint(os.Stderr, usageText)
			os.Exit(2)
		}
		var dir string
		if dir, err = config.Dir(); err == nil {
			if err = cache.Open(dir, 0).Clear(); err == nil {
				fmt.Println("cache cleared")
			}
		}
	case "version":
		fmt.Println("sidecar", api.Version)
	case "help", "-h", "--help":
		fmt.Print(usageText)
	default:
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "sidecar:", err)
		os.Exit(1)
	}
}

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	listen := fs.String("listen", "", "address to listen on (default from config, 127.0.0.1:8788)")
	allowRemote := fs.Bool("allow-remote", false, "allow listening on an address other than localhost")
	fs.Parse(args)

	c, err := config.Load()
	if err != nil {
		return err
	}
	if *listen != "" {
		c.Listen = *listen
	}
	host, _, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return fmt.Errorf("listen address %q: %w", c.Listen, err)
	}
	ip := net.ParseIP(host)
	local := host == "localhost" || (ip != nil && ip.IsLoopback())
	if !local && !*allowRemote {
		return fmt.Errorf("refusing to listen on %s: Sidecar is for this computer only (pass --allow-remote to override)", c.Listen)
	}
	if !local {
		log.Printf("warning: listening on %s; anyone who can reach it and has the token can use your plans", c.Listen)
	}
	if len(c.Adapters) == 0 {
		return errors.New("no adapters configured; run `sidecar setup` first")
	}
	r, err := setup.Build(c)
	if err != nil {
		return err
	}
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
	hs := &http.Server{Addr: c.Listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		hs.Shutdown(sctx)
	}()
	log.Printf("sidecar %s listening on http://%s with adapters %v", api.Version, c.Listen, r.Adapters())
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
