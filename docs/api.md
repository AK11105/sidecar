# API reference

Sidecar listens on `http://127.0.0.1:8788` by default. Every request needs your token, as `x-api-key: <token>` or `Authorization: Bearer <token>`. `sidecar token` prints it.

Requests from web pages are refused (any request with an `Origin` header other than Sidecar's own app), and so are requests to a host name other than `localhost` or `127.0.0.1`.

## Endpoints

| Method and path | Format |
| --- | --- |
| `POST /v1/messages` | Claude Messages, streaming with `"stream": true` |
| `POST /v1/chat/completions` | OpenAI Chat Completions, streaming with `"stream": true` |
| `POST /v1/responses` | OpenAI Responses, streaming with `"stream": true` |
| `GET /v1/models` | OpenAI-style model list of everything connected |
| `POST /sidecar/run` | one prompt in, plain text or JSON out |
| `POST /sidecar/compare` | one prompt to 2 to 4 models at once |
| `GET /sidecar/sessions` | list sessions |
| `GET /sidecar/sessions/{name}` | one session's saved messages |
| `DELETE /sidecar/sessions/{name}` | end a session |
| `GET /sidecar/status` | version, providers and whether any is paused |
| `GET /sidecar/health` | `{"ok": true}` |
| `GET /app/` | the Sidecar app (its pages load without the token, then use it) |
| `/sidecar/admin/…` | the settings API the app uses; it may change between versions, so script the CLI instead |

Two requests to the same session take turns.

Errors on `/v1/chat/completions` and `/v1/responses` use OpenAI's error shape. Everything else uses Anthropic's. The message always says what went wrong and, where it can, what to do about it.

## Sidecar options

On `/v1/messages`, `/v1/chat/completions` and `/v1/responses`, add a `sidecar` object to the body. In the official SDKs, pass it with `extra_body`.

```json
"sidecar": {
  "schema":    { "type": "object", "properties": { "name": { "type": "string" } } },
  "retries":   2,
  "session":   "my-chat",
  "use_cache": true
}
```

| Option | What it does |
| --- | --- |
| `schema` | a JSON Schema the answer must match |
| `retries` | how many times to ask again when the answer doesn't match (default 2) |
| `session` | keep this conversation under this name; send only the new message |
| `use_cache` | answer a repeat of this exact request from the cache |

The same options work as headers on any endpoint: `x-sidecar-session: my-chat` and `x-sidecar-use-cache: true`. Values in the body win.

### Schemas in each format's own field

- Messages: `"output_format": {"type": "json_schema", "schema": {...}}`
- Chat Completions: `"response_format": {"type": "json_schema", "json_schema": {"name": "x", "schema": {...}}}`, which is what the OpenAI SDK's `parse()` sends
- Responses: `"text": {"format": {"type": "json_schema", "name": "x", "schema": {...}}}`

When an answer still doesn't match after the retries, the response is a 422 with type `schema_error` and the validation errors.

## `/sidecar/run`

```json
{ "model": "claude-code/sonnet", "prompt": "...", "system": "...", "schema": {...},
  "retries": 2, "session": "name", "use_cache": false }
```

Only `model` and `prompt` are required. With a schema, the response body is the JSON itself. Without one, it's `{"text": "..."}`.

## `/sidecar/compare`

```json
{ "models": ["claude-code/sonnet", "codex/default"], "prompt": "...", "system": "...", "schema": {...} }
```

Give `prompt` or `messages`. The response lists one result per model, in the order you gave:

```json
{ "results": [
  { "model": "claude-code/sonnet", "adapter": "claude-code", "text": "...", "usage": {...}, "ms": 2140 },
  { "model": "codex/default", "error": { "type": "rate_limit_error", "message": "..." }, "ms": 310 }
] }
```

With a schema, each successful result has `json` in place of `text`. Sessions don't apply to compare.

## Response headers

| Header | Meaning |
| --- | --- |
| `x-sidecar-adapter` | the provider that answered |
| `x-sidecar-model` | the model it was asked for |
| `x-sidecar-attempts` | how many tries a schema took |
| `x-sidecar-cache` | `hit` or `miss`, when the cache was asked for |
| `x-sidecar-session` | the session name, when one was used |
| `x-sidecar-ignored` | settings the provider couldn't honour, like `temperature` |

## Status codes

| Code | When |
| --- | --- |
| 400 | the request is malformed, or names something that doesn't exist |
| 401 | the token is missing or wrong |
| 403 | the request came from a web page or a non-local host name |
| 404 | no provider or preset matches the model name |
| 409 | a session started on one provider was asked to continue on another |
| 422 | the answer didn't match the schema after the retries |
| 429 | the provider reported a usage limit, it's paused until that limit resets, or it was busy for too long; `Retry-After` says when to try again |
| 502 | the provider failed; the message says why |
| 503 | the provider's CLI isn't installed or can't be found |
