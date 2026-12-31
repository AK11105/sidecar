# Commands

Everything the `sidecar` command can do. The [app](app.md) covers most of it without a terminal.


| Command | What it does |
| --- | --- |
| `sidecar app` | open the Sidecar app in its own window, starting Sidecar if needed (in your browser when there's no window) |
| `sidecar app --browser` | open the Sidecar app in your browser instead |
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

