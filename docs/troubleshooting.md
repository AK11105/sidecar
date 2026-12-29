# Troubleshooting

Start with these two. They check everything and say what to fix.

```sh
sidecar doctor --live   # config, each CLI, sign-in, and one tiny request per provider
sidecar selftest        # ten checks against the running Sidecar, every endpoint
```

`doctor --live` and `selftest` send a few short requests, which use a little of your plan.

## Sidecar won't start or isn't answering

- **"Sidecar isn't running at http://127.0.0.1:8788"**: start it with `sidecar app` or `sidecar start`. To see an error as it happens, run `sidecar serve` in a terminal instead.
- **"127.0.0.1:8788 is already in use"**: another copy is running (check with `sidecar status`), or another program has the port. To use another port, set `listen = "127.0.0.1:8790"` at the top of the config.
- **It started at login but isn't answering**: look at the log file, `sidecar.log` in the config folder (see [Configuration](config.md) for where that is).
- **"no providers are set up yet"**: run `sidecar setup`.

## The app

- **The app asks for a token**: open it with `sidecar app`, or from Sidecar in your apps, which signs you in. Or paste the token from `sidecar token`.
- **"That token didn't work"**: the token was changed, perhaps with **Make a new token**. Open the app again with `sidecar app`.
- **The browser didn't open**: go to `http://127.0.0.1:8788/app/` yourself.
- **The Sidecar window doesn't open on Linux**: it needs WebKitGTK. Install `libwebkit2gtk-4.1-0` (Debian, Ubuntu) or `webkit2gtk4.1` (Fedora). Until then, Sidecar opens in your browser.
- **The Sidecar window doesn't open on Windows**: it needs Microsoft Edge WebView2, which comes with Windows 10 and 11. If it was removed, Sidecar says so and opens in your browser; installing WebView2 from Microsoft brings the window back.
- **There's no Sidecar icon in the tray on Linux**: your desktop doesn't show StatusNotifier icons. On GNOME, the AppIndicator extension adds them.
- **Sidecar isn't in my apps menu**: run `sidecar shortcut install`. On macOS it goes in the Applications folder inside your home folder.
- **"Start when I log in" fails on Linux**: that needs a systemd user session, which some systems and containers don't have. Add `sidecar start` to your desktop's startup applications instead.

## 401: missing or wrong token

Your project needs the token from `sidecar token`, as the SDK's `api_key`, or as an `x-api-key` or `Authorization: Bearer` header. If you ran `sidecar token rotate`, update your projects and restart Sidecar.

## 403: requests from web pages are not allowed

Sidecar only serves programs on your computer, not JavaScript in a browser tab. Call it from a backend, a script or a desktop app.

## 404: no adapter for model

Write the model as `provider/model`, like `claude-code/sonnet` or `local/llama3.2`. `GET /v1/models` lists what you've connected. A bare name like `sonnet` goes to your `default_adapter`.

## Claude Code

- **"Claude Code isn't signed in"**: run `claude` in a terminal and sign in with your Claude account. Then try again.
- **"Claude Code was not found"**: install it from <https://code.claude.com/docs>, then run `sidecar setup` again so Sidecar records where it is.
- **Works in a terminal but not when started at login**: Claude Code may need `node` on the PATH. `sidecar service install` saves the PATH you have when you run it, so run `sidecar service restart` from a terminal where `claude --version` works.
- **429, "reports a usage limit"**: your Claude plan's limit was reached. Sidecar pauses Claude Code until the reset time and says when in `sidecar status`. Other providers keep working.
- **Slow first answer**: starting Claude Code takes a few seconds. Add `warm = 1` to `[adapters.claude-code]` so a process is ready in advance.
- **A setting was ignored**: Claude Code can't take `temperature`, `top_p` or stop sequences. The `x-sidecar-ignored` header lists what was skipped.

## Codex

- **"Codex is not signed in"**: run `codex login` and sign in with your ChatGPT account.
- **"Codex was not found"**: `npm install -g @openai/codex`, then `sidecar setup` again.
- **Codex runs your own MCP servers or profile**: set `ignore_user_config = true` under `[adapters.codex]`.

## Ollama, LM Studio and API providers

- **"Nothing is answering at http://127.0.0.1:11434/v1"**: start Ollama or LM Studio. In LM Studio, also start its local server.
- **"returned 401" or "returned 403"**: the key is wrong or expired. Run `sidecar setup` to save a new one.
- **"model ... not found"**: use a name from `GET /v1/models`. For Ollama, `ollama pull <model>` first.
- **Keychain errors on Linux**: Sidecar uses the Secret Service (GNOME Keyring or KWallet). On a server without one, use `key = "env:MY_KEY"` and set that variable for Sidecar.

## Schemas

- **422 schema_error**: the model didn't produce matching JSON after the retries. The response lists the validation errors. Try a clearer prompt, a simpler schema, more `retries`, or a stronger model.
- **Some servers reject `response_format`**: set `native_schema = false` on that adapter, and Sidecar will put the schema in the prompt instead.

## Sessions and cache

- **409, session belongs to another adapter**: a session stays with the provider it started on. Use a new session name, or `sidecar sessions delete <name>`.
- **The cache didn't hit**: a cache hit needs the same model, messages, system prompt, schema and settings. Session requests are never cached. Responses say `x-sidecar-cache: hit` or `miss`.

## macOS: "cannot be opened because the developer cannot be verified"

This happens if you downloaded the archive in a browser. Run `xattr -d com.apple.quarantine "$(which sidecar)"`, or use the install script, which doesn't trigger it.

## Still stuck?

[Open an issue](https://github.com/AK11105/sidecar/issues/new/choose) with the output of `sidecar version` and `sidecar doctor`. Leave out your token and any keys.
