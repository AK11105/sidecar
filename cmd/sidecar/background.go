package main

import (
	"errors"
	"flag"
	"fmt"
	"github.com/AK11105/sidecar/internal/selfpath"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/AK11105/sidecar/internal/config"
)

// running reports whether a Sidecar answers at the configured address.
func running() bool {
	resp, err := callTimeout(http.MethodGet, "/sidecar/health", 2*time.Second)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func callTimeout(method, path string, d time.Duration) (*http.Response, error) {
	base, tok, err := client()
	if err != nil {
		return nil, err
	}
	req, _ := http.NewRequest(method, base+path, nil)
	req.Header.Set("x-api-key", tok)
	return (&http.Client{Timeout: d}).Do(req)
}

// startBackground starts `sidecar serve --background` with no terminal.
func startBackground() error {
	exe, err := selfpath.Exe()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "serve", "--background")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// ensureRunning starts Sidecar in the background unless it's already up.
func ensureRunning() (started bool, err error) {
	if running() {
		return false, nil
	}
	if err := startBackground(); err != nil {
		return false, fmt.Errorf("couldn't start Sidecar in the background: %w", err)
	}
	for i := 0; i < 60; i++ {
		time.Sleep(250 * time.Millisecond)
		if running() {
			return true, nil
		}
	}
	dir, _ := config.Dir()
	return true, fmt.Errorf("Sidecar didn't start. Its log may say why: %s", filepath.Join(dir, "sidecar.log"))
}

func startCmd() error {
	started, err := ensureRunning()
	if err != nil {
		return err
	}
	base, _, _ := client()
	if !started {
		fmt.Printf("Sidecar is already running at %s.\n", base)
		return nil
	}
	fmt.Printf("Sidecar is running in the background at %s.\nOpen the app with `sidecar app`, and stop it with `sidecar stop`.\n", base)
	return nil
}

// stopRunning asks the running Sidecar to stop and waits until it has.
func stopRunning() bool {
	resp, err := callTimeout(http.MethodPost, "/sidecar/admin/shutdown", 5*time.Second)
	if err != nil {
		return false
	}
	resp.Body.Close()
	for i := 0; i < 40 && running(); i++ {
		time.Sleep(250 * time.Millisecond)
	}
	return true
}

func stopCmd() error {
	if !running() {
		fmt.Println("Sidecar isn't running.")
		return nil
	}
	if !stopRunning() {
		return errors.New("Sidecar didn't respond to the stop request")
	}
	fmt.Println("Sidecar stopped.")
	return nil
}

func appCmd(args []string) error {
	fs := flag.NewFlagSet("app", flag.ExitOnError)
	inBrowser := fs.Bool("browser", false, "open the app in your browser, not in Sidecar's own window")
	printURL := fs.Bool("print-url", false, "start Sidecar if needed and print the app's address, with the token, instead of opening it")
	fs.Parse(args)
	if !*inBrowser && !*printURL {
		if app := windowApp(); app != "" {
			if err := openWindow(app); err == nil {
				fmt.Println("Opened the Sidecar app. It's also at its address in your browser; see `sidecar app --browser`.")
				return nil
			}
		}
	}
	if _, err := ensureRunning(); err != nil {
		return err
	}
	base, tok, err := client()
	if err != nil {
		return err
	}
	// The token travels in the fragment, which browsers never send to a
	// server; the app reads it once and removes it from the address bar.
	url := base + "/app/#token=" + tok
	if *printURL {
		fmt.Println(url)
		return nil
	}
	if err := openBrowser(url); err != nil {
		fmt.Printf("Open this address in your browser:\n  %s/app/\nand paste your token from `sidecar token`.\n", base)
		return nil
	}
	fmt.Printf("Opened the Sidecar app in your browser at %s/app/\nSidecar keeps running in the background after you close it. Stop it with `sidecar stop`.\n", base)
	return nil
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
