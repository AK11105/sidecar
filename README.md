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
  <a href="https://github.com/AK11105/sidecar/releases/latest"><b>Releases</b></a>
</p>

<br>

<p align="center"><a href="https://ak11105.github.io/sidecar/"><img src="docs/media/sidecar-ad.gif" alt="You already pay for Claude and ChatGPT. Then you build something, and the API sends a second bill for the same models. Sidecar points your code at the plan you already have." width="760"></a></p>
<p align="center"><sub>37 seconds. <a href="https://ak11105.github.io/sidecar/">Watch it with sound</a> on the Sidecar site, or <a href="docs/media/sidecar-ad.mp4">download the video</a>.</sub></p>

## Install

| | |
| --- | --- |
| **Windows** | [Download the setup](https://github.com/AK11105/sidecar/releases/latest/download/Sidecar-Windows-Setup.exe) |
| **macOS** | [Download for Mac](https://github.com/AK11105/sidecar/releases/latest/download/Sidecar-macOS.dmg) (Apple silicon and Intel) |
| **Linux** | [AppImage](https://github.com/AK11105/sidecar/releases/latest/download/Sidecar-Linux.AppImage) or [.deb](https://github.com/AK11105/sidecar/releases/latest/download/Sidecar-Linux.deb) |

Sidecar isn't signed with a paid Apple or Microsoft certificate yet, so your system may warn you the first time. [Here's how to open it](https://ak11105.github.io/sidecar/install/#windows-or-macos-says-the-app-isnt-safe).

Prefer the terminal or a package manager?

```sh
curl -fsSL https://raw.githubusercontent.com/AK11105/sidecar/main/install.sh | sh        # macOS and Linux
irm https://raw.githubusercontent.com/AK11105/sidecar/main/install.ps1 | iex              # Windows
brew tap AK11105/sidecar https://github.com/AK11105/sidecar && brew install sidecar     # Homebrew
scoop bucket add sidecar https://github.com/AK11105/sidecar; scoop install sidecar      # Scoop
```

Then open **Sidecar** from your apps. It finds Claude Code, Codex and local models on your computer, and can install Claude Code or Codex for you.

## Docs

Everything else is on the **[Sidecar site](https://ak11105.github.io/sidecar/)**:

- [Install](https://ak11105.github.io/sidecar/install/): every download, package managers, updating and removing
- [The app](https://ak11105.github.io/sidecar/app/): setting up and running Sidecar without the terminal
- [Using Sidecar](https://ak11105.github.io/sidecar/guide/): calling it from your code, JSON shapes, sessions, cache and compare
- [Providers](https://ak11105.github.io/sidecar/providers/), [API reference](https://ak11105.github.io/sidecar/api/), [Configuration](https://ak11105.github.io/sidecar/config/), [Commands](https://ak11105.github.io/sidecar/commands/)
- [Troubleshooting](https://ak11105.github.io/sidecar/troubleshooting/) and the [changelog](CHANGELOG.md)

Bug reports and new providers are welcome: see [Contributing](CONTRIBUTING.md) and [Support](SUPPORT.md).

## Fair use

Sidecar is for one person using their own accounts on their own computer.

- It uses only official CLIs, APIs and SDKs. It never logs in to a chat website and never touches browser cookies.
- It never reads or copies a CLI's login. Each CLI keeps its own sign-in.
- Requests count against your plan's usage limits, the same as using the CLI yourself.
- Don't share, pool or resell a plan through it. Each provider's terms still apply to how you use your plan.

Sidecar isn't made by or affiliated with Anthropic, OpenAI or Google.

## License

[MIT](LICENSE)
