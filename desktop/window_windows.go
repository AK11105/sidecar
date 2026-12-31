package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"fyne.io/systray"
	"github.com/jchv/go-webview2"
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	setWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
	callWindowProc   = user32.NewProc("CallWindowProcW")
	showWindowProc   = user32.NewProc("ShowWindow")
	setForeground    = user32.NewProc("SetForegroundWindow")
	isIconic         = user32.NewProc("IsIconic")
	messageBox       = user32.NewProc("MessageBoxW")
	shellExecute     = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
)

const (
	gwlpWndProc = ^uintptr(3) // -4
	wmClose     = 0x0010
	swHide      = 0
	swShow      = 5
	swRestore   = 9
)

var (
	view    webview2.WebView
	hwnd    uintptr
	oldProc uintptr
)

// routeLinks sends links that leave the app, like the docs, to the browser.
const routeLinks = `(function () {
  function leaves(href) {
    try { var u = new URL(href, location.href); return /^https?:$/.test(u.protocol) && u.origin !== location.origin; }
    catch (e) { return false; }
  }
  document.addEventListener("click", function (e) {
    var a = e.target && e.target.closest ? e.target.closest("a[href]") : null;
    if (a && (leaves(a.href) || a.target === "_blank")) { e.preventDefault(); window.sidecarOpenExternal(a.href); }
  }, true);
  window.open = function (href) { if (href) window.sidecarOpenExternal(new URL(href, location.href).href); return null; };
})();`

func runWindow(addr string) error {
	go func() {
		runtime.LockOSThread()
		startTray(func(onReady func()) { systray.Run(onReady, nil) })
	}()
	data := filepath.Join(os.Getenv("LOCALAPPDATA"), "Sidecar", "WebView")
	view = webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:  data,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title: "Sidecar", Width: 1120, Height: 780, Center: true, IconId: 1,
		},
	})
	if view == nil {
		systray.Quit()
		return errors.New("Sidecar needs Microsoft Edge WebView2 to show its window, and it isn't installed. Sidecar will open in your browser instead. You can get WebView2 from Microsoft's website")
	}
	defer view.Destroy()
	view.Bind("sidecarOpenExternal", func(link string) { openExternal(link) })
	view.Init(routeLinks)
	hwnd = uintptr(view.Window())
	// Closing the window leaves Sidecar in the notification area.
	oldProc, _, _ = setWindowLongPtr.Call(hwnd, gwlpWndProc, syscall.NewCallback(wndProc))
	view.Navigate(addr)
	view.Run()
	systray.Quit()
	return nil
}

func wndProc(h, msg, wp, lp uintptr) uintptr {
	if msg == wmClose {
		showWindowProc.Call(h, swHide)
		return 0
	}
	r, _, _ := callWindowProc.Call(oldProc, h, msg, wp, lp)
	return r
}

func showWindow() {
	if view == nil {
		return
	}
	view.Dispatch(func() {
		if r, _, _ := isIconic.Call(hwnd); r != 0 {
			showWindowProc.Call(hwnd, swRestore)
		} else {
			showWindowProc.Call(hwnd, swShow)
		}
		setForeground.Call(hwnd)
	})
}

func quitWindow() {
	if view != nil {
		view.Dispatch(func() { view.Terminate() })
	}
}

func trayIcon() []byte { return icon("icon.ico") }

func openURL(u string) {
	verb, _ := syscall.UTF16PtrFromString("open")
	target, _ := syscall.UTF16PtrFromString(u)
	shellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, swShow)
}

func hideConsole(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

func setLoginPath() {}

func fail(err error) {
	t, _ := syscall.UTF16PtrFromString("Sidecar")
	m, _ := syscall.UTF16PtrFromString(err.Error())
	messageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x40) // MB_ICONINFORMATION
}
