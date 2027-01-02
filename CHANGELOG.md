# Changelog

All notable changes to Sidecar are listed here. Versions follow [semantic versioning](https://semver.org).

## Unreleased

- Security: Sidecar is now built with Go 1.26.12 and newer `golang.org/x` libraries, which fixes known vulnerabilities in the 1.0.0 downloads.
- The Mac app now needs macOS 12 Monterey or newer.
- Releases come with build attestations and a list of dependencies (SBOM). `SECURITY.md` shows how to check a download.
- Sidecar opens in a window of its own on Windows, macOS and Linux, using the system's web view, instead of a browser tab. Closing the window leaves Sidecar running, with an icon in the tray or menu bar to open it again, open it in your browser, or quit. The browser and the command line still work as before; `sidecar app --browser` opens the app in the browser.
- `bench/` runs Terminal-Bench 4.1 through Sidecar and puts your results next to the published API results for Claude Sonnet 5.6 and Opus 5.6.
- Uninstalling on Windows now removes Sidecar even while it's running or still starting up, and updating over a running Sidecar no longer stops on a file in use.

## 1.0.0 - 2026-12-28

Sidecar 1.0 comes with an app. Open **Sidecar** from your Start menu, Applications folder or app menu, or run `sidecar app`, and set it up, try prompts and keep an eye on it in your browser. It runs in the background, so there's no terminal to keep open. The CLI still does everything it did.

Already on 0.1.0? Run the install command again to update, then `sidecar app`. Or download the new installer for your system.

### Installers
- Download Sidecar like any other app: a setup for Windows, one disk image for any Mac, and an AppImage and .deb for Linux, on every release.
- Each release has one clear download per system, and one Mac download that works on Apple silicon and Intel. The few `sidecar_*` archives left are for the install scripts, Homebrew and Scoop.
- Install with Homebrew (`brew tap AK11105/sidecar https://github.com/AK11105/sidecar && brew install sidecar`) or Scoop (`scoop bucket add sidecar https://github.com/AK11105/sidecar; scoop install sidecar`).
- The app installs Claude Code and Codex for you if they're missing, by running their official installers in a terminal window you can watch, and starts their own sign-in. Sidecar never sees your login.
- Sidecar finds Claude Code and Codex even when they were installed after it started.
- Starting at login and app shortcuts keep working after a Homebrew or Scoop update, and from an AppImage.

### A new look
- A new logo: a block with a smaller one bolted to its side, on the app, the installers, the docs and the launch film.

### The Sidecar app
- A browser-based app, served by Sidecar itself, for setting it up and keeping an eye on it on any system: providers, presets, a playground with compare, sessions, usage, project code and settings.
- Providers found on your computer (Claude Code, Codex, Ollama, LM Studio) are added with a click.
- Settings changed in the app apply at once, with no restart. A bad change is refused and leaves Sidecar running as it was.
- `sidecar app` opens it, starting Sidecar in the background if needed. Double-clicking `sidecar.exe` on Windows does the same.
- `sidecar shortcut install` adds Sidecar to the Start menu, the Applications folder or the Linux app menu; the install scripts do this for you.

### Running in the background
- `sidecar start` and `sidecar stop` run Sidecar without a terminal.
- Turning start-at-login on or off, from the app or the CLI, hands over to the new copy without dropping requests for long.
- `sidecar serve` now starts with no providers, so you can set it up from the app.
- On macOS, stopping Sidecar on purpose no longer restarts it straight away.

## 0.1.0 - 2026-12-26

The first release of Sidecar: one local API in front of the AI plans and models you already have. Point the Anthropic or OpenAI SDK at Sidecar, and your projects can use your own Claude plan, ChatGPT plan, local models or API keys.

### Install

**macOS and Linux**

```sh
curl -fsSL https://raw.githubusercontent.com/AK11105/sidecar/main/install.sh | sh
```

**Windows** (PowerShell)

```powershell
irm https://raw.githubusercontent.com/AK11105/sidecar/main/install.ps1 | iex
```

Then run `sidecar setup`. It finds what you have installed, tests each provider, and can start Sidecar whenever you log in.

### Highlights

- **Your plans as an API.** Claude Code and Codex run through their official CLIs, signed in as you. Sidecar never reads their logins.
- **Everything else too.** Ollama, LM Studio, Gemini, OpenAI, Groq, OpenRouter, vLLM and any other OpenAI-compatible server.
- **The APIs your code already speaks.** Claude Messages, OpenAI Chat Completions and OpenAI Responses, with streaming.
- **Any JSON shape.** Send a JSON Schema on any request and get back an answer that matches it, retried with the validation errors when the model misses. Works with the OpenAI SDK's `parse()` and Pydantic models.
- **Presets.** Save a model, system prompt and schema once, and call it as `preset/<name>`.
- **Sessions.** Name a conversation and send only the new message. With Claude Code, Sidecar continues Claude Code's own saved conversation.
- **Answer cache, only when you ask.** Add `use_cache` to a request to reuse identical answers.
- **Compare.** Send one prompt to up to four models at once.
- **Handles usage limits.** When a plan hits its limit, Sidecar pauses just that provider until it resets.
- **Fast.** One small binary, with optional warm Claude Code processes to skip the start-up wait.

### Everyday commands

`sidecar status`, `usage`, `sessions`, `examples`, `doctor --live`, `selftest`, and `service install | restart | uninstall` to run at login.

### Downloads

Builds for Windows, macOS and Linux, on Intel and ARM, are attached below with `checksums.txt`. The install scripts pick the right one and check it.

### Good to know

- Sidecar is for one person, on their own computer, with their own accounts. It listens on `127.0.0.1` only and needs a token.
- The demo clips in the README were recorded with stand-ins for Claude Code and Ollama.
- Sidecar isn't made by or affiliated with Anthropic, OpenAI or Google.
