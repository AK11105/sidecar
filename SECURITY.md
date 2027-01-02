# Security

Sidecar runs on your own computer and can use your AI plans, so security problems matter. Thank you for reporting them carefully.

## Reporting a problem

Please don't open a public issue for a security problem. Use GitHub's private reporting instead: on the repository's **Security** tab, choose **Report a vulnerability**.

Include what you found, how to reproduce it, and which version (`sidecar version`). You'll get a reply as soon as possible.

## How Sidecar protects you

- It listens on `127.0.0.1` only, unless you start it with `--allow-remote`.
- Every request needs a random token kept in a file only your user can read.
- Requests from web pages (with an `Origin` header) and to non-local host names are refused, which blocks DNS-rebinding attacks.
- API keys are stored in your system keychain or read from environment variables, never in the config file.
- Sidecar never reads the files where CLIs keep their logins, and never uses browser cookies.
- Claude Code and Codex run with their tools turned off, in empty folders.

## Checking a download

Releases after 1.0.0 carry a signed record of the workflow run that built each file. With the [GitHub CLI](https://cli.github.com):

```sh
gh attestation verify sidecar_linux_amd64.tar.gz --repo AK11105/sidecar
```

Each of those releases also lists its dependencies in `sidecar.spdx.json`.

## Supported versions

Fixes go into the latest release.
