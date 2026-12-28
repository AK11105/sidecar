<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/wordmark-dark.svg">
    <img src="docs/assets/wordmark-light.svg" alt="Sidecar" width="260">
  </picture>
</p>

<h3 align="center">Already paying for Claude Pro or ChatGPT Plus?<br>Use it in your own code.</h3>

<p align="center">Sidecar turns the AI plans you already pay for into a local API,<br>so your projects don't need a separate API bill.</p>

<p align="center">
  <a href="https://github.com/AK11105/sidecar/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/AK11105/sidecar?style=flat-square&color=C2410C&label=release"></a>
  <a href="https://github.com/AK11105/sidecar/actions/workflows/test.yml"><img alt="Tests" src="https://img.shields.io/github/actions/workflow/status/AK11105/sidecar/test.yml?branch=main&style=flat-square&label=tests"></a>
  <a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/github/license/AK11105/sidecar?style=flat-square&color=0B1026"></a>
  <img alt="Windows, macOS and Linux" src="https://img.shields.io/badge/platform-Windows%20%C2%B7%20macOS%20%C2%B7%20Linux-0B1026?style=flat-square">
</p>

<p align="center">
  <a href="https://ak11105.github.io/sidecar/"><b>Documentation</b></a> &nbsp;·&nbsp;
  <a href="#install"><b>Install</b></a> &nbsp;·&nbsp;
  <a href="#get-started"><b>Quick start</b></a> &nbsp;·&nbsp;
  <a href="docs/media/sidecar-ad.mp4"><b>Watch the film</b></a> &nbsp;·&nbsp;
  <a href="https://github.com/AK11105/sidecar/releases/latest"><b>Releases</b></a>
</p>

<br>

<p align="center"><a href="https://ak11105.github.io/sidecar/"><img src="docs/media/sidecar-ad.gif" alt="You already pay for Claude and ChatGPT. Then you build something, and the API sends a second bill for the same models. Sidecar points your code at the plan you already have." width="760"></a></p>
<p align="center"><sub>37 seconds. <a href="https://ak11105.github.io/sidecar/">Watch it with sound</a> on the Sidecar site, or <a href="docs/media/sidecar-ad.mp4">download the video</a>.</sub></p>

## Why Sidecar

You pay for Claude Pro or Max every month. Maybe ChatGPT Plus too. Then you build a script, a bot or a side project, and the API asks for its own key and its own bill, for the same models you already pay for.

Sidecar closes that gap. It runs on your computer and puts one standard API in front of the plans you already have, so the Anthropic and OpenAI SDKs work with them unchanged. Point your code at `http://127.0.0.1:8788` instead of the paid API, and your plan answers.

**What to know**

- It works through each provider's official CLI, Claude Code and Codex, signed in as you. Nothing is scraped and no logins are copied.
- Requests count against your plan's usage limits, the same as using the CLI yourself. When you hit a limit, Sidecar tells you and waits for the reset.
- It's for you, on your own computer. Don't share, pool or resell a plan through it; each provider's terms still apply.

## What you get

- **Your plans as an API.** Claude Pro or Max through Claude Code, and ChatGPT Plus or Pro through Codex.
- **Everything else too.** Ollama, LM Studio, Gemini, OpenAI, or any server that speaks the OpenAI API, behind the same address.
- **The APIs your code already uses.** Claude Messages, OpenAI Chat Completions and the OpenAI Responses API, streaming included. Change the base URL and you're done.
- **The exact JSON shape you want.** Send a JSON Schema with any request and Sidecar checks the answer against it, asking the model again with the errors until it fits.
- **Conversations that remember.** Name a session and send only the new message. Sidecar keeps the history.
- **Answers you can reuse.** Turn on the cache for a request and repeats come back instantly. It's off unless you ask.
- **Compare models side by side.** One call sends the same prompt to up to four models.
- **An app as well as a CLI.** Set up providers, try prompts, compare models and watch usage in the Sidecar app, on any system.
- **Private by design.** Sidecar listens on this computer only, needs a token, and never reads your logins.

## Install

| Your computer | Download |
| --- | --- |
| Windows | [Setup for Windows](https://github.com/AK11105/sidecar/releases/latest/download/Sidecar-Setup-windows-amd64.exe) |
| Mac (Apple silicon) | [Sidecar for Mac](https://github.com/AK11105/sidecar/releases/latest/download/Sidecar-macos-arm64.dmg) · [Intel Mac](https://github.com/AK11105/sidecar/releases/latest/download/Sidecar-macos-amd64.dmg) |
| Linux | [AppImage](https://github.com/AK11105/sidecar/releases/latest/download/Sidecar-linux-x86_64.AppImage) · [.deb](https://github.com/AK11105/sidecar/releases/latest/download/sidecar_linux_amd64.deb) · [.rpm](https://github.com/AK11105/sidecar/releases/latest/download/sidecar_linux_x86_64.rpm) |

Sidecar isn't signed with a paid Apple or Microsoft certificate yet, so your system may warn you the first time. [Here's how to open it anyway](https://ak11105.github.io/sidecar/install/#windows-or-macos-says-the-app-isnt-safe). ARM builds and more are on the [install page](https://ak11105.github.io/sidecar/install/).

**Homebrew:** `brew tap AK11105/sidecar https://github.com/AK11105/sidecar && brew install sidecar`

**Scoop:** `scoop bucket add sidecar https://github.com/AK11105/sidecar; scoop install sidecar`

**One line, for developers:**

```sh
curl -fsSL https://raw.githubusercontent.com/AK11105/sidecar/main/install.sh | sh     # macOS and Linux
irm https://raw.githubusercontent.com/AK11105/sidecar/main/install.ps1 | iex           # Windows PowerShell
```

You don't need Claude Code or Codex installed first: the app can run their official installers and sign-ins for you.

## Get started

Open **Sidecar** from your Start menu, Applications folder or app menu, or run:

```sh
sidecar app
```

The Sidecar app opens in your browser. It finds Claude Code, Codex, Ollama and LM Studio on your computer, adds them with a click, and shows the code to paste into your project. Sidecar keeps running in the background after you close it, so there's no terminal to keep open.

Prefer the terminal? Everything the app does, the CLI does too:

```sh
sidecar setup            # finds your CLIs and local servers, and tests each one
sidecar start            # run in the background (or `sidecar serve` to stay in this terminal)
sidecar examples         # code to paste, with your address and token filled in
```

<p align="center"><img src="docs/media/quickstart.gif" alt="Installing Sidecar, running setup and sending a first request" width="680"></p>
<p align="center"><sub>Install and setup in the terminal, recorded with stand-ins for the Claude Code CLI and Ollama, so no real plan was used. <a href="docs/media/quickstart.mp4">Watch as video</a>.</sub></p>

Setup walks you through each provider, then sends each one a short test request:

| Provider | What you need first |
| --- | --- |
| Claude Code (your Claude plan) | [Claude Code](https://code.claude.com/docs) installed and signed in |
| Codex (your ChatGPT plan) | the [Codex CLI](https://github.com/openai/codex) installed and signed in with `codex login` |
| Ollama or LM Studio | the app running on this computer |
| Gemini | an API key from Google AI Studio |
| Anything OpenAI-compatible | its base URL and, if it needs one, a key |

More on each in [Providers](docs/providers.md).

## Use it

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

<p align="center"><img src="docs/media/schema.gif" alt="Asking for a JSON Schema and getting back a matching answer" width="760"></p>
<p align="center"><sub>Recorded with a stand-in for the Claude Code CLI. <a href="docs/media/schema.mp4">Watch as video</a>.</sub></p>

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

<p align="center"><img src="docs/media/compare.gif" alt="Comparing two models, then checking status and usage" width="760"></p>
<p align="center"><sub>Recorded with stand-ins for the Claude Code CLI and Ollama. <a href="docs/media/compare.mp4">Watch as video</a>.</sub></p>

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

## Commands

| Command | What it does |
| --- | --- |
| `sidecar app` | open the Sidecar app, starting Sidecar if needed |
| `sidecar start` / `stop` | run in the background without a terminal, or stop it |
| `sidecar setup` | connect providers in the terminal; safe to run again |
| `sidecar serve` | run in this terminal |
| `sidecar shortcut install` | add Sidecar to your Start menu, Applications or app menu |
| `sidecar service install` / `restart` / `uninstall` | start at login, restart after a config change, or stop |
| `sidecar status` | is it running, and is any provider paused? |
| `sidecar examples` | ready-to-paste code with your token |
| `sidecar usage --days 7` | requests and tokens per provider |
| `sidecar sessions` | list or delete saved conversations |
| `sidecar doctor --live` | check config and providers |
| `sidecar selftest` | ten end-to-end checks against the running Sidecar |
| `sidecar token rotate` | make a new token |
| `sidecar cache clear` | delete saved answers |

## Docs

The full documentation lives at **[ak11105.github.io/sidecar](https://ak11105.github.io/sidecar/)**. The same pages are in the `docs` folder:

- [The app](docs/app.md): setting up and running Sidecar without the terminal
- [Providers](docs/providers.md): setting up each one, and the models they offer
- [API reference](docs/api.md): endpoints, Sidecar options and headers
- [Configuration](docs/config.md): every setting, with an [example file](docs/config.example.toml)
- [Troubleshooting](docs/troubleshooting.md): common problems and how to fix them
- [How it works](docs/how-it-works.md): what happens to a request
- [Changelog](CHANGELOG.md)

## Contributing

Bug reports, fixes and new providers are welcome. See [Contributing](CONTRIBUTING.md) and the [code of conduct](CODE_OF_CONDUCT.md), and [Support](SUPPORT.md) if you need help.

## Fair use

Sidecar is for one person using their own accounts on their own computer.

- It uses only official CLIs, APIs and SDKs. It never logs in to a chat website and never touches browser cookies.
- It never reads or copies a CLI's login. Each CLI keeps its own sign-in.
- It listens on `127.0.0.1` and asks for a token on every request.
- Don't share, pool or resell a plan through it. Each provider's terms still apply to how you use your plan.

Sidecar isn't made by or affiliated with Anthropic, OpenAI or Google.

## License

[MIT](LICENSE)
