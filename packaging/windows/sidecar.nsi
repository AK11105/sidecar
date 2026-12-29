; Windows installer for Sidecar. Built on Linux or Windows with makensis:
;   makensis -DVERSION=1.0.0 -DSRC=<folder with sidecar.exe> -DOUT=<setup.exe> packaging/windows/sidecar.nsi
; It installs for the current user only, so it needs no administrator rights.

Unicode true
SetCompressor /SOLID lzma
RequestExecutionLevel user
ManifestDPIAware true

!ifndef VERSION
  !error "Pass -DVERSION=x.y.z"
!endif
!ifndef NUMVER
  !define NUMVER ${VERSION}
!endif

Name "Sidecar"
Caption "Sidecar ${VERSION} setup"
BrandingText "Sidecar ${VERSION}"
OutFile "${OUT}"
InstallDir "$LOCALAPPDATA\Programs\sidecar"
InstallDirRegKey HKCU "Software\Sidecar" "InstallDir"

VIProductVersion "${NUMVER}.0"
VIAddVersionKey "ProductName" "Sidecar"
VIAddVersionKey "FileDescription" "Sidecar setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "MIT License"

!include "MUI2.nsh"
!include "LogicLib.nsh"

!define MUI_ICON "${SRC}\sidecar.ico"
!define MUI_UNICON "${SRC}\sidecar.ico"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "Set up Sidecar"
!define MUI_WELCOMEPAGE_TEXT "Sidecar turns the AI plans you already pay for into an API for your own code.$\r$\n$\r$\nIt installs just for you, so you don't need administrator rights. You'll find it in the Start menu as Sidecar, and as the sidecar command in new terminals."
!define MUI_COMPONENTSPAGE_SMALLDESC
!define MUI_FINISHPAGE_RUN "$INSTDIR\sidecar-app.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Open Sidecar"
!define MUI_FINISHPAGE_LINK "Read the guide"
!define MUI_FINISHPAGE_LINK_LOCATION "https://ak11105.github.io/sidecar/"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "${SRC}\LICENSE"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Sidecar"

; Stops every Sidecar running from the install folder, including one that
; was still starting up when "sidecar stop" asked it to quit, so its file can
; be replaced or removed.
!macro StopSidecar
  ${If} ${FileExists} "$INSTDIR\sidecar.exe"
    nsExec::Exec `"$INSTDIR\sidecar.exe" stop`
    Pop $0
  ${EndIf}
  ; Asks CIM rather than Get-Process, which can't see the path of a 64-bit
  ; program from the 32-bit PowerShell that this setup starts.
  nsExec::Exec `powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "Get-CimInstance Win32_Process | Where-Object { $$_.ExecutablePath -like '$INSTDIR\sidecar*.exe' } | ForEach-Object { Stop-Process -Id $$_.ProcessId -Force -ErrorAction SilentlyContinue }"`
  Pop $0
  Sleep 500
!macroend

; Deletes a file, waiting up to five seconds for Windows to let go of it.
!macro DeleteWithRetry FILE
  StrCpy $1 0
  ${Do}
    ClearErrors
    Delete "${FILE}"
    ${IfNot} ${FileExists} "${FILE}"
      ${Break}
    ${EndIf}
    IntOp $1 $1 + 1
    ${If} $1 >= 10
      Delete /REBOOTOK "${FILE}"
      ${Break}
    ${EndIf}
    Sleep 500
  ${Loop}
!macroend

; Adds or removes the install folder in the user's PATH. PowerShell's
; SetEnvironmentVariable also tells open programs that PATH changed.
!macro EditPath WHAT
  nsExec::Exec `powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "$$d = '$INSTDIR'; $$p = [Environment]::GetEnvironmentVariable('Path', 'User'); if ($$p -eq $$null) { $$p = '' }; $$parts = @($$p -split ';' | Where-Object { $$_ -ne '' -and $$_ -ne $$d }); if ('${WHAT}' -eq 'add') { $$parts += $$d }; [Environment]::SetEnvironmentVariable('Path', ($$parts -join ';'), 'User')"`
  Pop $0
!macroend


Section "Sidecar" SecMain
  SectionIn RO
  SetOutPath "$INSTDIR"
  ; Stop a running copy so its file can be replaced.
  !insertmacro StopSidecar
  File "${SRC}\sidecar.exe"
  File "${SRC}\sidecar-app.exe"
  File "${SRC}\sidecar.ico"
  File "${SRC}\LICENSE"
  File "${SRC}\README.md"
  WriteUninstaller "$INSTDIR\Uninstall Sidecar.exe"

  ; Start menu, opening the app in its own window.
  CreateShortCut "$SMPROGRAMS\Sidecar.lnk" "$INSTDIR\sidecar-app.exe" "" "$INSTDIR\sidecar-app.exe" 0 SW_SHOWNORMAL "" "Use your AI plans from your own code"

  !insertmacro EditPath add

  WriteRegStr HKCU "Software\Sidecar" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayName" "Sidecar"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST_KEY}" "Publisher" "Sidecar"
  WriteRegStr HKCU "${UNINST_KEY}" "URLInfoAbout" "https://github.com/AK11105/sidecar"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\sidecar.ico"
  WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "UninstallString" '"$INSTDIR\Uninstall Sidecar.exe"'
  WriteRegStr HKCU "${UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\Uninstall Sidecar.exe" /S'
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1
SectionEnd

Section "Start Sidecar when I sign in" SecLogin
  ; Keeps Sidecar running in the background, so your code can always reach it.
  nsExec::Exec `"$INSTDIR\sidecar.exe" service install`
  Pop $0
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecMain} "Sidecar, its Start menu entry, and the sidecar command for terminals."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecLogin} "Run Sidecar in the background from when you sign in, with no window to keep open. You can change this later in the app."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  nsExec::Exec `"$INSTDIR\sidecar.exe" service uninstall`
  Pop $0
  !insertmacro StopSidecar
  !insertmacro EditPath remove
  Delete "$SMPROGRAMS\Sidecar.lnk"
  !insertmacro DeleteWithRetry "$INSTDIR\sidecar.exe"
  !insertmacro DeleteWithRetry "$INSTDIR\sidecar-app.exe"
  RMDir /r "$LOCALAPPDATA\Sidecar\WebView"
  RMDir "$LOCALAPPDATA\Sidecar"
  Delete "$INSTDIR\sidecar.ico"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\Uninstall Sidecar.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${UNINST_KEY}"
  DeleteRegKey HKCU "Software\Sidecar"
  ; Your settings and token stay in your Sidecar config folder, in case you reinstall.
SectionEnd
