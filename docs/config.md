# Configuration

`sidecar setup` writes the config file for you. You only need this page to change something by hand.

**Where it lives**

| System | Path |
| --- | --- |
| Windows | `%AppData%\sidecar\config.toml` |
| macOS | `~/Library/Application Support/sidecar/config.toml` |
| Linux | `~/.config/sidecar/config.toml` |

Set `SIDECAR_HOME` to use another folder. The same folder holds the token, the usage log, sessions and the cache. Restart Sidecar after an edit, with `sidecar service restart` or by stopping and starting `sidecar serve`. `sidecar doctor` checks the file.

A full example is in [config.example.toml](config.example.toml).

## Top level

| Setting | Default | Meaning |
| --- | --- | --- |
| `listen` | `"127.0.0.1:8788"` | address and port. Sidecar refuses a non-local address unless you start it with `--allow-remote`. |
| `default_adapter` | set by setup | provider for bare model names like `sonnet` |

Put top-level settings before the first `[section]`, because TOML puts everything after a section header inside that section.

## `[adapters.<name>]`

`<name>` is the prefix in model names, as in `local/llama3.2`. `preset` is reserved.

| Setting | For | Meaning |
| --- | --- | --- |
| `type` | all | `"claude-code"`, `"codex"` or `"openai-compatible"` |
| `path` | CLIs | full path to `claude` or `codex`; setup fills it in |
| `concurrency` | all | requests at once (Claude Code 2, Codex 1, others 8) |
| `warm` | Claude Code | processes to keep ready per model and system prompt (0 to turn off) |
| `ignore_user_config` | Codex | don't load your own `~/.codex/config.toml` |
| `base_url` | OpenAI-compatible | the server's base URL, usually ending in `/v1` |
| `key` | OpenAI-compatible | `"keychain"` or `"env:NAME"`. Never the key itself; Sidecar refuses to start if one is in the file. |
| `native_schema` | OpenAI-compatible | `false` if the server can't take a JSON Schema in `response_format` |

To save or replace a key in the keychain, run `sidecar setup` again.

## `[presets.<name>]`

Call a preset with `model: "preset/<name>"`.

| Setting | Meaning |
| --- | --- |
| `model` | the model to use, like `"claude-code/sonnet"` |
| `system` | a system prompt, put before any system prompt in the request |
| `schema` | a JSON Schema, as a string |
| `schema_file` | or a path to a schema file |
| `retries` | tries after a mismatch (default 2) |

A schema in the request wins over the preset's.

## `[cache]`

| Setting | Default | Meaning |
| --- | --- | --- |
| `ttl` | `"168h"` | how long saved answers last, as a Go duration like `"24h"` or `"30m"` |

The cache is only used by requests that ask for it with `use_cache`.

## Environment

| Variable | Meaning |
| --- | --- |
| `SIDECAR_HOME` | folder for the config and all of Sidecar's data |
