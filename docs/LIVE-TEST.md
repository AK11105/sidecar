# Testing Sidecar for real on Windows

The automated tests use a stand-in for the `claude` program. This guide checks Sidecar against your real Claude Code login. The checks send about a dozen short requests, which use a little of your Claude plan.

You need Git, Go 1.23 or newer, and Claude Code, all on PATH. Open PowerShell and check:

```powershell
git --version
go version          # if this fails: winget install GoLang.Go, then open a new window
claude --version    # if this fails: install Claude Code first
```

## 1. Build Sidecar from the branch

```powershell
git clone -b phase-2-sessions-cache https://github.com/AK11105/sidecar.git
cd sidecar
go build -o sidecar.exe ./cmd/sidecar
.\sidecar.exe version
```

Expected: `sidecar dev`.

## 2. Set it up

```powershell
.\sidecar.exe setup
```

Say yes to adding Claude Code, read the note on Anthropic's terms, and accept it. Say yes to signing in if Claude Code is not signed in yet; the sign-in happens on Anthropic's own page. Add Ollama or a Gemini key only if you want them. Setup ends by printing the base URL and your local token.

## 3. Check the adapters

```powershell
.\sidecar.exe doctor --live
```

Expected, with your own numbers:

```text
config: C:\Users\<you>\AppData\Roaming\sidecar\config.toml (1 adapters, 0 presets)
claude-code: Claude Code <the version claude reports>
claude-code: 4 models
claude-code: test request answered "OK" (N tokens in, M out)
```

`N tokens in` is worth noting: a one-line prompt should be small, so a large number means Claude Code still adds hidden context.

## 4. Start the server

In a second PowerShell window, in the same folder:

```powershell
.\sidecar.exe serve
```

Expected: `sidecar dev listening on http://127.0.0.1:8788 with adapters [claude-code]`. Leave it running.

## 5. Run the self-test

Back in the first window:

```powershell
.\sidecar.exe selftest
# or, to use less of your plan:
.\sidecar.exe selftest --model claude-code/haiku
```

Expected: ten `PASS` lines and `10 passed, 0 failed`.

| Check | What it proves |
| --- | --- |
| health, token, models | The server runs, refuses requests without the token, and sees Claude Code |
| plain message | `/v1/messages` gets a real answer (`PONG`) |
| streamed message | Text arrives in pieces, ending with `message_stop` |
| plain chat | `/v1/chat/completions` works, with a system prompt |
| schema override, twice | `claude -p --json-schema` with tools off returns JSON that matches |
| session | A second turn remembers a number from the first, through `--resume` |
| cache | No caching without `use_cache`; a repeat with it is a `hit` |

## 6. Try it by hand (optional)

```powershell
$h = @{ "x-api-key" = (.\sidecar.exe token) }
$run = "http://127.0.0.1:8788/sidecar/run"

# Schema override: expect three colour names
Invoke-RestMethod $run -Method Post -Headers $h -ContentType "application/json" `
  -Body '{"model":"claude-code/sonnet","prompt":"Name the primary colours of light","schema":{"type":"array","items":{"type":"string"},"minItems":3,"maxItems":3}}'

# Session: the second answer should be 42
Invoke-RestMethod $run -Method Post -Headers $h -ContentType "application/json" `
  -Body '{"model":"claude-code/sonnet","prompt":"Remember 42. Reply OK.","session":"try"}'
Invoke-RestMethod $run -Method Post -Headers $h -ContentType "application/json" `
  -Body '{"model":"claude-code/sonnet","prompt":"Which number did I give you? Only the number.","session":"try"}'
Invoke-RestMethod "http://127.0.0.1:8788/sidecar/sessions/try" -Method Delete -Headers $h

# Cache: the second request prints hit
1..2 | ForEach-Object {
  (Invoke-WebRequest $run -Method Post -Headers $h -ContentType "application/json" -UseBasicParsing `
    -Body '{"model":"claude-code/sonnet","prompt":"Say hello","use_cache":true}').Headers["x-sidecar-cache"]
}
```

## If something fails

- **`claude not runnable` in doctor:** Claude Code is not on PATH for that window. Set its full path, for example `path = "C:\\Users\\<you>\\AppData\\Roaming\\npm\\claude.cmd"`, under `[adapters.claude-code]` in the config file.
- **`Claude Code returned no result`:** run `claude -p "hi"` on its own. If that fails too, sign in again with `claude auth login`.
- **A schema check fails with a `schema_error`:** paste the line; it says what the model returned and why it did not match.
- **A usage-limit error (429):** your plan's limit was reached. Sidecar pauses that adapter until the reset time it was given.

The usage log is at `%AppData%\sidecar\usage.jsonl`: one line per request, with tokens and timings and no prompt text.
