# The Sidecar app

The Sidecar app lets you set up and run Sidecar without the terminal. It opens in a window of its own, works the same on Windows, macOS and Linux, and sits alongside the command line rather than replacing it. Everything you change in one shows up in the other.

## Open it

There are three ways in, and they all show the same Sidecar:

- **The Sidecar window:** open **Sidecar** from the Start menu on Windows, Applications on macOS, or your app menu on Linux, or run `sidecar app`. This is the default when you installed with the Windows setup, the Mac disk image, the AppImage or the .deb.
- **Your browser:** run `sidecar app --browser`, pick **Open in browser** from Sidecar's tray icon, or go to `http://127.0.0.1:8788/app/`. The browser asks for your token the first time; `sidecar token` shows it.
- **The command line:** every setting in the app is also a `sidecar` command. See [Commands](commands.md).

Opening the app starts Sidecar in the background if it isn't running, then shows the app, already signed in. Opening it again shows the window that's already open, rather than a second one.

### The window and the tray icon

Closing the window doesn't stop Sidecar. It keeps running, so your projects keep working, and its icon stays in the notification area on Windows or the menu bar on macOS. Its menu has **Open Sidecar**, **Open in browser** and **Quit Sidecar**. **Quit Sidecar** stops Sidecar too, like `sidecar stop`.

On Linux the icon shows on desktops with a StatusNotifier tray, like KDE Plasma, or GNOME with the AppIndicator extension. On other desktops, closing the window closes it and Sidecar keeps running in the background; open Sidecar again to get the window back.

Links to other sites, like these docs, open in your browser.

The window uses the web view your system already has: Microsoft Edge WebView2 on Windows, which comes with Windows 10 and 11, Safari's WebKit on macOS, and WebKitGTK on Linux (`libwebkit2gtk-4.1-0` on Debian and Ubuntu). Where there isn't one, Sidecar opens in your browser instead.

If you installed only the command line, with the install script, Homebrew, Scoop or an archive, `sidecar app` opens the app in your browser. Run `sidecar shortcut install` once to add it to your apps.

## What's in it

| Page | What you can do |
| --- | --- |
| **Overview** | See that Sidecar is running, copy the base URL and token, and spot a provider that's paused after a usage limit. |
| **Providers** | Add Claude Code, Codex, Ollama or LM Studio (found on your computer automatically), Gemini, or any OpenAI-compatible API. Test, edit, remove, or pick the default. |
| **Try it** | Send a prompt to any model, with optional instructions, a JSON Schema, a session name or the cache. Compare up to four models side by side. |
| **Presets** | Save a model, instructions and a JSON shape under one name, then call it as `preset/<name>`. |
| **Sessions** | Read or end the conversations Sidecar is keeping. |
| **Usage** | Requests, tokens and errors per provider for the last day, week, month or quarter. |
| **Connect a project** | Code for the Anthropic and OpenAI SDKs, JavaScript and curl, with your token filled in. |
| **Settings** | Start at login, restart or stop Sidecar, the default provider, how long saved answers last, a new token, and the log. |

Changes apply at once. Sidecar checks a change before saving it, so a mistake, like a key that isn't set, leaves everything running as it was and tells you what to fix.

## Keep it running

You choose how Sidecar runs. All three use the same settings.

| How | Start it with | It stops when |
| --- | --- | --- |
| In the background | the app, or `sidecar start` | you press **Stop** in Settings, run `sidecar stop`, or log out |
| At every login | **Start when I log in** in Settings, or `sidecar service install` | you turn that off |
| In a terminal | `sidecar serve` | you press Ctrl+C or close the terminal |

Turning **Start when I log in** on or off from the app restarts Sidecar once, which takes a few seconds; the page reconnects by itself.

## Is it safe?

The app is part of Sidecar itself, so it's only reachable from your own computer. Its pages hold no secrets: they ask Sidecar for everything using your token, like any other program. Sidecar refuses requests from other web pages, and requests that arrive under another host name.

The token reaches the app through the part of the address after `#`, which browsers never send to a server. The app saves it in your browser and removes it from the address bar. If you use **Make a new token**, every project needs the new one, and the app switches over by itself.

API keys you add go to your system keychain. The app never shows them again, and they never go into the config file.
