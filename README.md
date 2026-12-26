# Sidecar

Sidecar is a small local gateway. It gives your own projects one API in front of the AI plans and models you already have:

- **Your plans**, through the providers' official CLIs signed in as you (Claude Code first, Codex next).
- **Your other models**, through one OpenAI-compatible adapter (Ollama, LM Studio, Gemini's OpenAI-compatible endpoint, OpenAI, and similar).
- **Any response shape you ask for**: name a JSON Schema and Sidecar returns exactly that, validated and retried.

It speaks the Claude Messages API first (`POST /v1/messages`) and OpenAI Chat Completions too (`POST /v1/chat/completions`).

Sidecar is not a hosted service and not a local OpenRouter. Each person runs their own copy on their own computer and connects their own accounts.

## Status

Phase 1 is in progress. See [docs/PLAN.md](docs/PLAN.md) for the design.

## Ground rules

- Only official APIs, SDKs and CLIs. Sidecar never logs into a chat website and never uses browser cookies or session tokens.
- Sidecar never reads or copies a CLI's login files. Each CLI keeps its own login.
- It listens on `127.0.0.1` only and needs a local bearer token.
- One person per install. Plan logins are never shared or pooled.
