# Installs the latest Sidecar on Windows.
#   irm https://raw.githubusercontent.com/AK11105/sidecar/main/install.ps1 | iex
# Set $env:SIDECAR_VERSION = "v0.1.0" first to pick a version.
$ErrorActionPreference = "Stop"
$repo = "AK11105/sidecar"
$arch = if ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture -eq "Arm64") { "arm64" } else { "amd64" }
$base = if ($env:SIDECAR_VERSION) { "https://github.com/$repo/releases/download/$($env:SIDECAR_VERSION)" } else { "https://github.com/$repo/releases/latest/download" }
$asset = "sidecar_windows_$arch.zip"
$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("sidecar-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
    Write-Host "Downloading $asset..."
    Invoke-WebRequest -UseBasicParsing "$base/$asset" -OutFile "$tmp\$asset"
    Invoke-WebRequest -UseBasicParsing "$base/checksums.txt" -OutFile "$tmp\checksums.txt"
    $want = (Get-Content "$tmp\checksums.txt" | Where-Object { $_ -match " $([regex]::Escape($asset))$" }) -replace " .*", ""
    $got = (Get-FileHash "$tmp\$asset" -Algorithm SHA256).Hash.ToLower()
    if (-not $want -or $want -ne $got) { throw "The download's checksum didn't match, so nothing was installed. Please try again." }
    $dir = if ($env:SIDECAR_INSTALL_DIR) { $env:SIDECAR_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "Programs\sidecar" }
    New-Item -ItemType Directory -Force -Path $dir | Out-Null
    Expand-Archive -Force "$tmp\$asset" $tmp\out
    Copy-Item -Force "$tmp\out\sidecar.exe" "$dir\sidecar.exe"
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if (-not ($userPath -split ";" | Where-Object { $_ -eq $dir })) {
        [Environment]::SetEnvironmentVariable("Path", ($userPath.TrimEnd(";") + ";" + $dir), "User")
        $env:Path += ";$dir"
        Write-Host "Added $dir to your PATH. New terminals will find sidecar."
    }
    Write-Host ("Installed " + (& "$dir\sidecar.exe" version) + " to $dir")
    & "$dir\sidecar.exe" shortcut install *> $null
    if ($LASTEXITCODE -eq 0) { Write-Host "Added Sidecar to your Start menu." }
    Write-Host ""
    Write-Host "Next, open Sidecar from the Start menu, or run:"
    Write-Host "  sidecar app"
    Write-Host "Or set it up in the terminal with: sidecar setup"
} finally {
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
