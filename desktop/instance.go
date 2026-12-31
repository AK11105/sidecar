package main

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Only one Sidecar window runs at a time. The first one listens on a port on
// 127.0.0.1 and writes it to a file; a later launch asks it to show itself.

const showLine = "sidecar: show"

func lockFile() string {
	dir := os.Getenv("SIDECAR_HOME")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(base, "sidecar")
	}
	return filepath.Join(dir, "window.port")
}

func askRunningToShow() bool {
	b, err := os.ReadFile(lockFile())
	if err != nil {
		return false
	}
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+strings.TrimSpace(string(b)), time.Second)
	if err != nil {
		return false
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.Write([]byte(showLine + "\n")); err != nil {
		return false
	}
	reply, _ := bufio.NewReader(c).ReadString('\n')
	return strings.TrimSpace(reply) == "ok"
}

var launchListener net.Listener

func listenForLaunches(show func()) (stop func()) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return func() {}
	}
	launchListener = ln
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	if f := lockFile(); f != "" {
		os.MkdirAll(filepath.Dir(f), 0o700)
		os.WriteFile(f, []byte(port+"\n"), 0o600)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				c.SetDeadline(time.Now().Add(2 * time.Second))
				line, _ := bufio.NewReader(c).ReadString('\n')
				if strings.TrimSpace(line) == showLine {
					c.Write([]byte("ok\n"))
					show()
				}
			}(c)
		}
	}()
	return forgetLaunches
}

// forgetLaunches stops listening and removes the file, if it is still ours.
func forgetLaunches() {
	if launchListener == nil {
		return
	}
	_, port, _ := net.SplitHostPort(launchListener.Addr().String())
	launchListener.Close()
	if b, err := os.ReadFile(lockFile()); err == nil && strings.TrimSpace(string(b)) == port {
		os.Remove(lockFile())
	}
}
