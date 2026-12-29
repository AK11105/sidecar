package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=11.0
#cgo LDFLAGS: -framework Cocoa -framework WebKit -mmacosx-version-min=11.0
#include <stdlib.h>
void sc_run(const char *url, const void *icon, int iconLen);
void sc_show_window(void);
void sc_quit(void);
*/
import "C"

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

// Cocoa needs its windows made on the process's first thread.
func init() { runtime.LockOSThread() }

func runWindow(addr string) error {
	cu := C.CString(addr)
	defer C.free(unsafe.Pointer(cu))
	ic := icon("menubar.png")
	C.sc_run(cu, unsafe.Pointer(&ic[0]), C.int(len(ic)))
	return nil
}

func showWindow() { C.sc_show_window() }
func quitWindow() { C.sc_quit() }

//export goOpenExternal
func goOpenExternal(u *C.char) { openExternal(C.GoString(u)) }

//export goOpenInBrowser
func goOpenInBrowser() { go openInBrowser() }

//export goQuit
func goQuit() { go quitAll() }

func openURL(u string) { exec.Command("open", u).Start() }

func hideConsole(*exec.Cmd) {}

// setLoginPath gives Sidecar the PATH from a login shell. Apps opened from
// Finder or the Dock get a short one that leaves out where claude and codex
// usually live.
func setLoginPath() {
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "/bin/zsh"
	}
	cmd := exec.Command(sh, "-l", "-c", `printf '%s' "$PATH"`)
	done := make(chan []byte, 1)
	go func() {
		out, _ := cmd.Output()
		done <- out
	}()
	select {
	case out := <-done:
		if p := strings.TrimSpace(string(out)); p != "" {
			os.Setenv("PATH", p)
		}
	case <-time.After(5 * time.Second):
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
	}
}

func fail(err error) { fmt.Fprintln(os.Stderr, "Sidecar:", err) }
