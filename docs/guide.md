# Using Sidecar

How to call Sidecar from your code, and what it can do.

## Call it from your code

Sidecar runs at `http://127.0.0.1:8788`. Your token is shown by `sidecar token`.

**Anthropic SDK**

```python
import anthropic

client = anthropic.Anthropic(base_url="http://127.0.0.1:8788", api_key="sc-...")
msg = client.messages.create(
    model="claude-code/sonnet",
    max_tokens=1024,
    messages=[{"role": "user", "content": "Write a haiku about Mondays"}],
)
print(msg.content[0].text)
```

**OpenAI SDK**

```python
from openai import OpenAI

client = OpenAI(base_url="http://127.0.0.1:8788/v1", api_key="sc-...")
r = client.chat.completions.create(
    model="codex/default",
    messages=[{"role": "user", "content": "Write a haiku about Mondays"}],
)
print(r.choices[0].message.content)
```

**curl**

```sh
curl http://127.0.0.1:8788/v1/messages \
  -H "x-api-key: $(sidecar token)" -H "content-type: application/json" \
  -d '{"model":"local/llama3.2","max_tokens":512,"messages":[{"role":"user","content":"Hi"}]}'
```

### Pick a model

| Write | Goes to |
| --- | --- |
| `claude-code/sonnet`, `claude-code/opus`, `claude-code/haiku` | Claude Code, on your Claude plan |
| `codex/default` or `codex/<model>` | Codex, on your ChatGPT plan |
| `<name>/<model>`, like `local/qwen3` or `gemini/gemini-2.5-flash` | the provider you named `<name>` in setup |
| `preset/<name>` | a saved preset (below) |
| a bare name, like `sonnet` | your default provider |

`GET /v1/models` lists everything you've connected.

## Features

### Any JSON shape

<p align="center"><img src="media/schema.gif" alt="Asking for a JSON Schema and getting back a matching answer" width="760"></p>
<p align="center"><sub>Recorded with a stand-in for the Claude Code CLI. <a href="https://github.com/AK11105/sidecar/blob/main/docs/media/schema.mp4">Watch as video</a>.</sub></p>

Send a JSON Schema and you get back JSON that matches it. If the model misses, Sidecar sends it the validation errors and asks again (twice by default). The simplest way is `/sidecar/run`, which returns just the JSON:

```sh
curl http://127.0.0.1:8788/sidecar/run -H "x-api-key: $(sidecar token)" -d '{
  "model": "claude-code/sonnet",
  "prompt": "Pull the action items out of: send the deck, book the room",
  "schema": {"type": "array", "items": {"type": "string"}}
}'
# ["Send the deck", "Book the room"]
```

It works on every endpoint: `output_format` or `sidecar.schema` on `/v1/messages`, `response_format` on Chat Completions, and `text.format` on Responses. The OpenAI SDK's `response_format=MyPydanticModel` works as is.

### Presets

Save a system prompt, schema and model once, then call it by name:

```toml
[presets.action-items]
model  = "claude-code/sonnet"
system = "Pull out the action items from the text you are given."
schema = '{"type":"object","properties":{"items":{"type":"array","items":{"type":"string"}}},"required":["items"]}'
```

```python
client.messages.create(model="preset/action-items", max_tokens=1024,
                       messages=[{"role": "user", "content": notes}])
```

### Sessions

Give a conversation a name and send only the new message. With Claude Code, Sidecar continues Claude Code's own saved conversation, so the history isn't sent again.

```python
client.messages.create(model="claude-code/sonnet", max_tokens=1024,
    messages=[{"role": "user", "content": "And what comes after that?"}],
    extra_body={"sidecar": {"session": "trip-planning"}})
```

`sidecar sessions` lists them, and `sidecar sessions delete trip-planning` ends one.

### Answer cache

Add `"use_cache": true` to a request and an identical later request is answered from disk. The response header `x-sidecar-cache` says `hit` or `miss`. Nothing is cached unless you ask. Saved answers last 7 days, and `sidecar cache clear` removes them.

### Compare

<p align="center"><img src="media/compare.gif" alt="Comparing two models, then checking status and usage" width="760"></p>
<p align="center"><sub>Recorded with stand-ins for the Claude Code CLI and Ollama. <a href="https://github.com/AK11105/sidecar/blob/main/docs/media/compare.mp4">Watch as video</a>.</sub></p>

```sh
curl http://127.0.0.1:8788/sidecar/compare -H "x-api-key: $(sidecar token)" -d '{
  "models": ["claude-code/sonnet", "codex/default", "local/qwen3"],
  "prompt": "Name a good first programming language and say why in one line"
}'
```

Each model answers in parallel, and you get every answer with its time and token counts. A model that fails doesn't stop the others.

### Built for real use

- **Fast.** One small Go binary. Claude Code can keep a warm process ready (`warm = 1`), so a request skips the start-up wait.
- **Handles limits.** When a plan reports a usage limit, Sidecar pauses that provider until it resets and tells you so. Other providers keep working.
- **Knows what it used.** `sidecar usage` shows requests and tokens per provider.
- **Checks itself.** `sidecar doctor --live` and `sidecar selftest` test every provider and endpoint and say what to fix.

