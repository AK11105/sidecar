---
hide:
  - navigation
  - toc
---

<div class="hero" markdown>
<img class="wordmark" src="assets/wordmark-light.svg#only-light" alt="Sidecar">
<img class="wordmark" src="assets/wordmark-dark.svg#only-dark" alt="Sidecar">
<p class="tagline"><b>Already paying for Claude Pro or ChatGPT Plus? Use it in your own code.</b></p>

Sidecar turns the AI plans you already pay for into a local API, so your projects don't need a separate API bill.

[Install](#install){ .md-button .md-button--primary } [GitHub](https://github.com/AK11105/sidecar){ .md-button }
</div>

<div class="demo" markdown>
<video src="media/sidecar-ad.mp4" poster="media/sidecar-ad-poster.png" autoplay muted loop playsinline controls style="width:100%;border-radius:10px"></video>
<br><small>37 seconds. Turn the sound on with the speaker button.</small>
</div>

## Why Sidecar

You pay for Claude Pro or Max every month. Maybe ChatGPT Plus too. Then you build a script, a bot or a side project, and the API asks for its own key and its own bill, for the same models you already pay for.

Sidecar closes that gap. It runs on your computer and puts one standard API in front of the plans you already have, so the Anthropic and OpenAI SDKs work with them unchanged. Point your code at `http://127.0.0.1:8788` instead of the paid API, and your plan answers.

!!! note "What to know"
    - It works through each provider's official CLI, Claude Code and Codex, signed in as you. Nothing is scraped and no logins are copied.
    - Requests count against your plan's usage limits, the same as using the CLI yourself.
    - It's for you, on your own computer. Don't share, pool or resell a plan through it; each provider's terms still apply.

## What you get

<div class="grid-features" markdown>
<div markdown>
### Use the plans you have
Claude Code and Codex run through their official CLIs, signed in as you.
</div>
<div markdown>
### Bring everything else
Ollama, LM Studio, Gemini, OpenAI or any OpenAI-compatible server.
</div>
<div markdown>
### Your SDK, unchanged
Claude Messages, Chat Completions and Responses, with streaming. Change the base URL.
</div>
<div markdown>
### Any JSON shape
Send a JSON Schema and get an answer that matches it, checked and retried.
</div>
<div markdown>
### Sessions and cache
Keep a conversation by name. Reuse answers, only when you ask.
</div>
<div markdown>
### An app and a CLI
Set up, try prompts and watch usage in the Sidecar app, or do it all from the terminal.
</div>
<div markdown>
### Private by design
Listens on this computer only, needs a token, never reads your logins.
</div>
</div>

## Install

=== "macOS and Linux"

    ```sh
    curl -fsSL https://raw.githubusercontent.com/AK11105/sidecar/main/install.sh | sh
    ```

=== "Windows"

    ```powershell
    irm https://raw.githubusercontent.com/AK11105/sidecar/main/install.ps1 | iex
    ```

=== "From source"

    ```sh
    go install github.com/AK11105/sidecar/cmd/sidecar@latest
    ```

The scripts download the latest [release](https://github.com/AK11105/sidecar/releases), check its checksum and put `sidecar` on your PATH.

## Get started

Open **Sidecar** from your Start menu, Applications folder or app menu, or run `sidecar app`. The [Sidecar app](app.md) opens in your browser, finds what's on your computer, and adds it with a click. Sidecar keeps running in the background after you close it.

Prefer the terminal? The CLI does everything the app does:

```sh
sidecar setup            # finds your CLIs and local servers, and tests each one
sidecar start            # run in the background (or `sidecar serve` to stay in this terminal)
sidecar examples         # code to paste, with your address and token filled in
```

What each provider needs is on [Providers](providers.md).

<div class="demo" markdown>
![Installing Sidecar, running setup and sending a first request](media/quickstart.gif)
<br><small>Install and setup in the terminal, recorded with stand-ins for the Claude Code CLI and Ollama, so no real plan was used.</small>
</div>

## Send a request

Sidecar runs at `http://127.0.0.1:8788`, and `sidecar token` prints your token.

=== "Anthropic SDK"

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

=== "OpenAI SDK"

    ```python
    from openai import OpenAI

    client = OpenAI(base_url="http://127.0.0.1:8788/v1", api_key="sc-...")
    r = client.chat.completions.create(
        model="codex/default",
        messages=[{"role": "user", "content": "Write a haiku about Mondays"}],
    )
    print(r.choices[0].message.content)
    ```

=== "curl"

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
| `<name>/<model>`, like `local/qwen3` | the provider you named `<name>` in setup |
| `preset/<name>` | a saved preset |
| a bare name, like `sonnet` | your default provider |

## Any JSON shape

<div class="demo" markdown>
![Asking for a JSON Schema and getting back a matching answer](media/schema.gif)
<br><small>Recorded with a stand-in for the Claude Code CLI.</small>
</div>

```sh
curl http://127.0.0.1:8788/sidecar/run -H "x-api-key: $(sidecar token)" -d '{
  "model": "claude-code/sonnet",
  "prompt": "Pull the action items out of: send the deck, book the room",
  "schema": {"type": "array", "items": {"type": "string"}}
}'
# ["Send the deck", "Book the room"]
```

Schemas work on every endpoint, including the OpenAI SDK's `parse()` with a Pydantic model. Details are in the [API reference](api.md).

## Compare models

<div class="demo" markdown>
![Comparing two models, then checking status and usage](media/compare.gif)
<br><small>Recorded with stand-ins for the Claude Code CLI and Ollama.</small>
</div>

## Fair use

Sidecar is for one person using their own accounts on their own computer. It uses only official CLIs, APIs and SDKs, never logs in to a chat website, and never reads a CLI's login. Don't share, pool or resell a plan through it; each provider's terms still apply.
