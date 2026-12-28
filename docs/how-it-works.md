# How it works

```
your project ──▶ Sidecar (127.0.0.1:8788) ──▶ claude -p          (your Claude plan)
  Anthropic SDK      │                    ├──▶ codex exec        (your ChatGPT plan)
  OpenAI SDK         │                    └──▶ OpenAI-compatible (Ollama, Gemini, ...)
  curl               └── token check, routing, schema, sessions, cache, limits
```

1. **Check.** The request must come from this computer, have no web-page `Origin`, and carry your token.
2. **Translate.** Messages, Chat Completions and Responses requests all become one internal request: a system prompt, a list of messages, and an optional schema.
3. **Route.** The model name picks a provider: `claude-code/sonnet` goes to Claude Code, `preset/name` loads a saved preset, and a bare name goes to your default provider.
4. **Wait its turn.** Each provider has a small queue (`concurrency`). If a provider recently reported a usage limit, Sidecar answers 429 right away instead of trying.
5. **Run.**
   - **Claude Code** runs as `claude -p` in an empty folder, with tools, MCP servers and Claude Code's own system prompt turned off, so it behaves like a plain model. With `warm` set, a process is already waiting.
   - **Codex** runs as `codex exec` in a read-only sandbox, in an empty folder.
   - **OpenAI-compatible** servers get a normal HTTP request with your key from the keychain.
6. **Shape.** With a schema, Sidecar pulls the JSON out of the answer, checks it, and if it doesn't match, asks again with the errors.
7. **Answer.** The result goes back in the format you asked in, streamed if you asked, with `x-sidecar-*` headers that say what happened. A line goes into the usage log (no prompts or answers).

**Sessions** keep a conversation on disk under its name. Claude Code continues its own saved conversation in that session's folder, so only the new turn is sent. Other providers get the saved history with each turn.

**The cache** stores an answer under a hash of everything that affects it (provider, model, system prompt, messages, settings and schema), only when the request asks for it.

**What Sidecar never does:** read a CLI's login files, use browser cookies, scrape a website, or listen on the network. Each CLI handles its own sign-in, exactly as when you use it yourself.

**The app** is a page that Sidecar serves at `/app/`. Its files load without the token and hold nothing secret; the page then calls Sidecar's API with your token like any other client. Its settings API checks each change by building it before saving it, then swaps it into the running Sidecar, so nothing restarts.
