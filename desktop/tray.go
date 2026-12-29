//go:build windows || linux

package main

import "fyne.io/systray"

// startTray puts Sidecar in the tray: the notification area on Windows, and
// on Linux any desktop with a StatusNotifier tray, like KDE, or GNOME with
// the AppIndicator extension.
func startTray(start func(onReady func())) {
	start(func() {
		systray.SetIcon(trayIcon())
		systray.SetTooltip("Sidecar")
		open := systray.AddMenuItem("Open Sidecar", "Show the Sidecar window")
		browser := systray.AddMenuItem("Open in browser", "Open the Sidecar app in your browser")
		systray.AddSeparator()
		quit := systray.AddMenuItem("Quit Sidecar", "Stop Sidecar and close the window")
		systray.SetOnTapped(showWindow)
		go func() {
			for {
				select {
				case <-open.ClickedCh:
					showWindow()
				case <-browser.ClickedCh:
					openInBrowser()
				case <-quit.ClickedCh:
					go quitAll()
				}
			}
		}()
	})
}
