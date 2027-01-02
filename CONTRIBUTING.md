# Contributing

Thanks for helping. Bug reports, fixes and new providers are all welcome.

## Build and test

You need Go 1.26.12 or newer (older Go downloads it for you).

```sh
go build ./cmd/sidecar
go test ./...
gofmt -l .        # should print nothing
go vet ./...
```

The tests don't need any account: they use a stand-in for the `claude` and `codex` CLIs. To check against your real logins, run `sidecar doctor --live` and `sidecar selftest`.

## Layout

| Folder | What's in it |
| --- | --- |
| `cmd/sidecar` | the command-line tool |
| `internal/api` | the HTTP server and each API format |
| `internal/providers` | Claude Code, Codex and OpenAI-compatible providers |
| `internal/router`, `internal/sched` | model names to providers, queues and usage-limit pauses |
| `internal/schema`, `internal/session`, `internal/cache` | schemas, sessions and the answer cache |
| `internal/setup`, `internal/service`, `internal/config` | setup, start-at-login and the config file |

## Adding a provider

A provider implements `core.Adapter` (`Name`, `Harness`, `Models`, `Run`). Providers that can continue their own conversations also implement `core.Resumer`. Look at `internal/providers/codex` for a small example.

New providers must use an official CLI, API or SDK. Pull requests that read login files, use browser cookies or scrape a website won't be accepted.

## Pull requests

- Keep each one to one change, with tests.
- Run `gofmt`, `go vet` and `go test ./...` first.
- Add a line to the top of `CHANGELOG.md` if users will notice the change.

## Releasing

1. Move the changes under a new version heading at the top of `CHANGELOG.md`, like `## 1.1.0 - 2027-01-15`, and merge that to `main`.
2. Tag it: `git tag v1.1.0 && git push origin v1.1.0`, or use **Draft a new release** on GitHub and create the tag there.
3. The release workflow tests, builds all six platforms, and attaches the archives, `checksums.txt` and the install scripts to the release, with the changelog section as its notes.
