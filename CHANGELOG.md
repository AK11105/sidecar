# Changelog

All notable changes to Sidecar are listed here. Versions follow [semantic versioning](https://semver.org).

## 0.1.0 - 2026-12-26

The first release.

### Providers
- Claude Code, using your own Claude plan through the official `claude` CLI, with optional warm processes for faster answers.
- Codex, using your own ChatGPT plan through the official `codex` CLI.
- Any OpenAI-compatible server: Ollama, LM Studio, Gemini, OpenAI, Groq, OpenRouter, vLLM and more.

### API
- Claude Messages (`/v1/messages`), OpenAI Chat Completions (`/v1/chat/completions`) and OpenAI Responses (`/v1/responses`), all with streaming.
- `/v1/models`, `/sidecar/run`, `/sidecar/compare`, `/sidecar/status` and `/sidecar/sessions`.
- JSON Schema on any request, with validation and automatic retries.
- Presets: a saved model, system prompt and schema behind one name.
- Sessions that keep a conversation's history, continuing Claude Code's own conversation where it can.
- An answer cache that's used only when a request asks for it.
- Usage limits pause just that provider until it resets.

### Tools
- One-line install for Windows, macOS and Linux.
- Guided `sidecar setup` that checks each provider.
- `sidecar service` to start at login; `status`, `usage`, `sessions`, `examples`, `doctor` and `selftest`.
- Error messages that say how to fix the problem.
