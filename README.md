# Sidecar

Sidecar is a small local gateway. It gives your own projects one API in front of the AI plans and models you already have:

- **Your plans**, through the providers' official CLIs signed in as you (Claude Code first, Codex next).
- **Your other models**, through one OpenAI-compatible adapter (Ollama, LM Studio, Gemini's OpenAI-compatible endpoint, OpenAI, and similar).
- **Any response shape you ask for**: name a JSON Schema and Sidecar returns exactly that, validated and retried.

It speaks the Claude Messages API first (`POST /v1/messages`) and OpenAI Chat Completions too (`POST /v1/chat/completions`).

Sidecar is not a hosted service and not a local OpenRouter. Each person runs their own copy on their own computer and connects their own accounts.

## Status

Phase 1 is in progress. See [docs/PLAN.md](docs/PLAN.md) for the design.

## Quick start

```sh
go build -o sidecar ./cmd/sidecar   # or sidecar.exe on Windows
./sidecar setup                     # connect Claude Code, Ollama, a Gemini key...
./sidecar serve                     # listens on 127.0.0.1:8788
./sidecar token                     # the local token your projects send
```

Use it from the official SDKs by pointing them at Sidecar:

```python
import anthropic
client = anthropic.Anthropic(base_url="http://127.0.0.1:8788", api_key="<sidecar token>")
msg = client.messages.create(model="claude-code/sonnet", max_tokens=1024,
                             messages=[{"role": "user", "content": "Hello"}])
```

```python
import openai
client = openai.OpenAI(base_url="http://127.0.0.1:8788/v1", api_key="<sidecar token>")
```

### Ask for any shape

Add a JSON Schema and Sidecar returns an answer that matches it, retrying with the validation errors when the model misses:

```sh
curl http://127.0.0.1:8788/sidecar/run -H "x-api-key: $TOKEN" -d '{
  "model": "claude-code/sonnet",
  "prompt": "Pull the action items out of: send the deck, book the room",
  "schema": {"type": "array", "items": {"type": "string"}}
}'
# ["Send the deck", "Book the room"]
```

The same works on `/v1/messages` (a `sidecar.schema` field, or `output_format`) and on `/v1/chat/completions` (`response_format`). Save a prompt, schema and model as a preset and call it as `model: "preset/<name>"`; see [docs/config.example.toml](docs/config.example.toml).

### Model names

- `claude-code/sonnet`, `claude-code/opus`, or any model name Claude Code accepts.
- `<adapter>/<model>` for an OpenAI-compatible adapter, such as `local/qwen3` or `gemini/gemini-2.5-flash`.
- `preset/<name>` for a saved preset.
- A bare name goes to `default_adapter`.

Responses carry `x-sidecar-adapter`, `x-sidecar-model`, `x-sidecar-attempts`, and `x-sidecar-ignored` (settings a CLI could not honour, such as `temperature`).

## Ground rules

- Only official APIs, SDKs and CLIs. Sidecar never logs into a chat website and never uses browser cookies or session tokens.
- Sidecar never reads or copies a CLI's login files. Each CLI keeps its own login.
- It listens on `127.0.0.1` only and needs a local bearer token.
- One person per install. Plan logins are never shared or pooled.
