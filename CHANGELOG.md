# Changelog

All notable changes to Sidecar are listed here. Versions follow [semantic versioning](https://semver.org).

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
