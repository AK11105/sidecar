package main

import (
	"net/url"
	"testing"
	"time"
)

func TestASecondLaunchShowsTheFirstWindow(t *testing.T) {
	t.Setenv("SIDECAR_HOME", t.TempDir())
	if askRunningToShow() {
		t.Fatal("found a window before one was open")
	}
	shown := make(chan bool, 1)
	stop := listenForLaunches(func() { shown <- true })
	if !askRunningToShow() {
		t.Fatal("a second launch didn't reach the first")
	}
	select {
	case <-shown:
	case <-time.After(2 * time.Second):
		t.Fatal("the first window wasn't asked to show itself")
	}
	stop()
	if askRunningToShow() {
		t.Fatal("found a window after it closed")
	}
}

func TestOnlyTheAppsOwnAddressStaysInTheWindow(t *testing.T) {
	for addr, local := range map[string]bool{
		"http://127.0.0.1:8788/app/#token=x": true,
		"http://localhost:8788/app/":         true,
		"https://127.0.0.1:8788/":            false,
		"https://ak11105.github.io/sidecar/": false,
		"http://example.com/":                false,
	} {
		u, _ := url.Parse(addr)
		if isLocal(u) != local {
			t.Errorf("isLocal(%s) = %v", addr, !local)
		}
	}
}
