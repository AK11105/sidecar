# The Sidecar app

The Sidecar app lets you set up and run Sidecar without the terminal. It opens in your browser, works the same on Windows, macOS and Linux, and sits alongside the command line rather than replacing it. Everything you change in one shows up in the other.

## Open it

- **From your apps:** the install script adds Sidecar to the Start menu on Windows, to `~/Applications` on macOS and to your app menu on Linux. Click it.
- **From a terminal:** run `sidecar app`.
- **On Windows:** double-clicking `sidecar.exe` opens the app too.

Opening the app starts Sidecar in the background if it isn't running, then opens `http://127.0.0.1:8788/app/` in your browser, already signed in. Closing the browser tab doesn't stop Sidecar, so your projects keep working.

If you installed Sidecar another way, run `sidecar shortcut install` once to add it to your apps.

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
