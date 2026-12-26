# Sidecar plan

Sidecar is one Go program that runs on each user's own computer. Projects call one local API; Sidecar sends each request to the backend the caller names, and can force the answer into any JSON Schema.

## Scope

- **In:** a few adapters, schema override, presets, a one-call JSON endpoint, sessions, an opt-in answer cache, Claude Messages and OpenAI Chat formats.
- **Out:** a provider catalogue, a routing engine, automatic switching between providers, hosting for other people.

## API

| Format | Path | Phase |
| --- | --- | --- |
| Claude Messages (main) | `POST /v1/messages` | 1 |
| OpenAI Chat Completions | `POST /v1/chat/completions` | 1 |
| Models list | `GET /v1/models` | 1 |
| One-call JSON | `POST /sidecar/run` | 1 |
| OpenAI Responses | `POST /v1/responses` | 3 |

Inside, every request becomes one Messages-shaped request. Sidecar's own endpoints live under `/sidecar`.

Model names are `adapter/model`, for example `claude-code/sonnet` or `local/qwen3`, or `preset/<name>` for a saved preset.

## Schema override

1. The caller names a JSON Schema: `sidecar.schema` on `/v1/messages`, `response_format` on `/v1/chat/completions`, `schema` on `/sidecar/run`, or in a preset.
2. Sidecar asks the backend for it natively where it can: `claude -p --json-schema`, Codex's output schema, or the API's structured output. Otherwise it adds instructions to the prompt.
3. Sidecar validates the final answer itself. If it is not valid, it retries with the validation errors (twice by default), then returns 422 with what failed.

## Sessions

A request can name a session (`sidecar.session`, `session` on `/sidecar/run`, or `x-sidecar-session`). The caller sends only the new turns; Sidecar keeps the history in its folder. Claude Code resumes its own conversation with `--resume` and runs in a folder kept for that session, so history is not resent. Other adapters get the saved history prepended. A session stays with the adapter it started on (409 otherwise). `GET /sidecar/sessions`, `GET` and `DELETE /sidecar/sessions/{name}`.

## Answer cache

Off unless a request sets `use_cache` (or `x-sidecar-use-cache: true`). The key covers the adapter, model, system prompt, messages, schema and sampling settings. Answers last 7 days by default (`[cache] ttl`). Session requests are never cached. Responses say `x-sidecar-cache: hit`, `miss` or `skipped`.

## Adapters

| Adapter | Connect with | Covers | Phase |
| --- | --- | --- | --- |
| Claude Code | the user's own Claude login | Claude models on their plan | 1 |
| OpenAI-compatible | base URL, key if needed | Ollama, LM Studio, Gemini's compatible endpoint, OpenAI | 1 |
| Codex | the user's own ChatGPT login | OpenAI models on their plan | 2 |
| Antigravity | not offered | its terms forbid use as a model backend | never |

### Claude Code

Runs the unmodified `claude` binary in print mode with its own login (never `--bare`, which ignores the subscription login):

- `--system-prompt-file` replaces the default system prompt.
- `--tools ""` removes the built-in tools; `--strict-mcp-config` loads no MCP servers.
- `--no-session-persistence`; an empty temporary working folder per run.
- `--output-format stream-json --verbose --include-partial-messages` for streaming.
- `--json-schema` for schema override.

Phase 2 adds a warm pool of processes started with `--input-format stream-json`, keyed by model and system prompt.

## Provider rules

- **Anthropic:** subscription login is for ordinary use of Claude Code; routing plan credentials for other users and collecting login tokens are not allowed. Sidecar runs the unmodified CLI and never reads its credentials. <https://code.claude.com/docs/en/legal-and-compliance.md>
- **OpenAI:** Codex's pricing page lists the CLI under Plus; Free and Go list only the desktop app. <https://learn.chatgpt.com/docs/pricing.md>
- **Google:** Antigravity's terms forbid use as "a raw model proxy for an external agent loop or inference backend". Use a Gemini API key through the OpenAI-compatible adapter. <https://antigravity.google/terms>

## Security

- Binds to `127.0.0.1`; another address needs an explicit flag.
- Every request needs the local bearer token; CORS is off.
- API keys live in the system keychain.
- CLI prompts go through stdin, never the command line.

## Phases

1. **Core (built):** server, token, config, Messages and Chat endpoints, Claude Code and OpenAI-compatible adapters, schema override with validation and retry, presets, `/sidecar/run`, `setup` and `doctor`.
2. **Sessions and speed:** sessions and the opt-in answer cache (built), then warm Claude Code processes and Codex through `codex app-server`.
3. **Later:** compare two models side by side, Responses API, a local setup page, start at login.

Dropped: folder mode.

## Still to check

- That `claude -p --json-schema` works with `--tools ""` on a real login.
- How much hidden context Claude Code still adds with its prompt replaced.
- How long a cold `claude -p` start takes, to size the warm pool.
