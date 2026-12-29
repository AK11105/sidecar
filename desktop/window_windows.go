package main

import (
	"fmt"
	"os/exec"
	"syscall"
	"unsafe"

	"github.com/jchv/go-webview2"
)

func show(url string) error {
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		WindowOptions: webview2.WindowOptions{Title: "Sidecar", Width: 1120, Height: 780, Center: true, IconId: 1},
	})
	if w == nil {
		return fmt.Errorf("Microsoft Edge WebView2 isn't installed. Get it from https://go.microsoft.com/fwlink/p/?LinkId=2124703 and open Sidecar again")
	}
	defer w.Destroy()
	w.Navigate(url)
	w.Run()
	return nil
}

func hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func fail(err error) {
	t, _ := syscall.UTF16PtrFromString("Sidecar")
	m, _ := syscall.UTF16PtrFromString(err.Error())
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
}
