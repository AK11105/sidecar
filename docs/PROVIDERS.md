# Providers

Sidecar talks to each provider the way that provider supports: through its official CLI, or through its API. `sidecar setup` adds them for you; this page explains what each one needs and how it behaves.

## Claude Code (your Claude plan)

**You need:** [Claude Code](https://code.claude.com/docs) installed and signed in with your Claude account. Run `claude` once and follow the sign-in.

**Models:** `claude-code/sonnet`, `claude-code/opus`, `claude-code/haiku`, `claude-code/fable`, or any model name Claude Code accepts with `--model`.

**How it runs:** each request starts `claude -p` in an empty temporary folder with every tool turned off, your system prompt in place of Claude Code's own, and no MCP servers. Claude Code keeps its own login; Sidecar never reads it.

**Good to know**

- Settings like `temperature`, `top_p` and `stop_sequences` can't be passed to Claude Code. Sidecar answers anyway and lists what it couldn't honour in the `x-sidecar-ignored` header.
- Starting Claude Code takes a moment. Set `warm = 1` on the adapter to keep one process ready per model and system prompt, which takes that wait away for most requests.
- `concurrency` (2 by default) is how many requests run at once. Others wait their turn.
- When your plan hits its usage limit, Sidecar pauses Claude Code until the time Claude Code reports, and answers with a 429 that says so.
- Sessions continue Claude Code's own conversation, so only the new message is sent.

## Codex (your ChatGPT plan)

**You need:** the [Codex CLI](https://github.com/openai/codex) (`npm install -g @openai/codex`), signed in with `codex login` using your ChatGPT account. Codex is included with ChatGPT Plus, Pro, Business and Enterprise plans.

**Models:** `codex/default` uses Codex's own default. `codex/<model>` passes a model name to `codex exec --model`.

**How it runs:** `codex exec --json --ephemeral --sandbox read-only`, in an empty temporary folder, with your system prompt as Codex's developer instructions. Schemas go through Codex's own `--output-schema`.

**Good to know**

- Set `ignore_user_config = true` to stop Codex loading your own `~/.codex/config.toml` (MCP servers, profiles) for Sidecar's requests.
- `concurrency` is 1 by default.
- Codex's `exec` mode hands over each message when it's complete, so streaming requests get the answer in larger pieces rather than word by word.

## Ollama and LM Studio

**You need:** the app running. Setup finds Ollama at `127.0.0.1:11434` and LM Studio at `127.0.0.1:1234` and adds it as `local`.

**Models:** `local/<model>`, using the names the app lists, like `local/llama3.2`. `GET /v1/models` shows them.

## Gemini

**You need:** an API key from [Google AI Studio](https://aistudio.google.com/apikey). Setup saves it in your system keychain.

**Models:** `gemini/<model>`, like `gemini/gemini-2.5-flash`.

Sidecar uses Gemini's OpenAI-compatible endpoint. The Gemini API's free tier has its own rate limits, separate from a Google AI Pro subscription.

## Any OpenAI-compatible server

OpenAI, Groq, OpenRouter, Together, vLLM, llama.cpp's server and many more speak the same API. In setup, choose "Add another server", give it a short name (used as the model prefix), its base URL (usually ending in `/v1`) and a key if it needs one.

```toml
[adapters.groq]
type = "openai-compatible"
base_url = "https://api.groq.com/openai/v1"
key = "keychain"            # or "env:GROQ_API_KEY"
```

Set `native_schema = false` if a server doesn't support `response_format` with a JSON Schema. Sidecar then puts the schema in the prompt and still checks the answer.

## What Sidecar won't do

Sidecar doesn't log in to chat websites, use browser cookies, or read the files where CLIs keep their logins. A provider that only offers a web chat or an app isn't something Sidecar can connect to. Google's Antigravity is one example: its terms don't allow using it as a model backend for other programs.
