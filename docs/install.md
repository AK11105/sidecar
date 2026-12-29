# Install

Pick the download for your computer, or use your package manager. Everything is free, and installs just for you, with no administrator rights needed (the .deb is the exception, as it installs system-wide).

## Download

| Your computer | Download |
| --- | --- |
| Windows (also runs on Windows on ARM) | [Sidecar-Windows-Setup.exe](https://github.com/AK11105/sidecar/releases/latest/download/Sidecar-Windows-Setup.exe) |
| Mac, Apple silicon or Intel | [Sidecar-macOS.dmg](https://github.com/AK11105/sidecar/releases/latest/download/Sidecar-macOS.dmg) |
| Linux, any distribution (x86-64) | [Sidecar-Linux.AppImage](https://github.com/AK11105/sidecar/releases/latest/download/Sidecar-Linux.AppImage) |
| Debian, Ubuntu (x86-64) | [Sidecar-Linux.deb](https://github.com/AK11105/sidecar/releases/latest/download/Sidecar-Linux.deb) |

On Fedora and other distributions, use the AppImage. On Linux with an ARM processor, use the one-line install below.

=== "Windows"

    Run the setup and follow its steps. It adds **Sidecar** to your Start menu, adds the `sidecar` command to new terminals, and can start Sidecar when you sign in. Remove it from **Settings > Apps > Installed apps** like any other app.

=== "macOS"

    Open the disk image and drag **Sidecar** into **Applications**, then open it from there. It opens in its own window and stays in the menu bar when you close it.

=== "Linux"

    **AppImage:** make it executable (`chmod +x Sidecar-Linux.AppImage`, or tick "Allow executing" in its properties) and open it. The first time, it adds Sidecar to your app menu. Keep the file where it is, or open it again after moving it.

    **.deb:** open it with your software installer, or run `sudo apt install ./Sidecar-Linux.deb`. Then open **Sidecar** from your app menu.

## Windows or macOS says the app isn't safe

Sidecar isn't signed with a paid Microsoft or Apple developer certificate yet, so the first time you open it, your system warns you. Sidecar is open source, and you can see exactly what it does in [its code](https://github.com/AK11105/sidecar).

=== "Windows"

    If you see **Windows protected your PC**, click **More info**, then **Run anyway**.

=== "macOS"

    If macOS says it can't check Sidecar for malicious software, click **Done**. Open **System Settings**, go to **Privacy & Security**, scroll down, click **Open Anyway** next to Sidecar, and confirm.

    If macOS still won't open it, run this once in Terminal:

    ```sh
    xattr -dr com.apple.quarantine /Applications/Sidecar.app
    ```

## Package managers

These keep Sidecar up to date along with everything else.

=== "Homebrew"

    ```sh
    brew tap AK11105/sidecar https://github.com/AK11105/sidecar
    brew install sidecar
    ```

    Then `sidecar shortcut install` adds Sidecar to your Applications folder. Update with `brew upgrade sidecar`.

=== "Scoop"

    ```powershell
    scoop bucket add sidecar https://github.com/AK11105/sidecar
    scoop install sidecar
    ```

    Scoop adds Sidecar to your Start menu. Update with `scoop update sidecar`.

## One-line install for developers

These download the latest release, check its checksum, put `sidecar` on your PATH and add it to your apps.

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

## Claude Code and Codex

To use your Claude or ChatGPT plan, Sidecar runs the official Claude Code or Codex program. You don't need to install them first. On the **Providers** page, the app can run each one's official installer for you, then its own sign-in, each in a terminal window you can watch. The sign-in happens in the program and your browser, and Sidecar never sees your login.

You can also install them yourself from [Claude Code's setup guide](https://code.claude.com/docs/en/setup) and [Codex's page](https://github.com/openai/codex).

## Updating and removing

Install a newer version the same way you installed this one, and your settings carry over. To remove Sidecar, uninstall it the way you installed it. Your settings and token stay in your Sidecar folder, in case you come back.
