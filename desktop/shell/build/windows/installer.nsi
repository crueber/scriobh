; The Windows installer of the desktop app (the Go shell): desktop/shell/scripts/build-windows.sh compiles it with
; makensis, passing VERSION, VERSIONWITHBUILD, SRCDIR, OUTFILE, ICON, LICENSE and ESTIMATEDSIZE.
;
; It replaces the installer the Tauri bundler made, and has to behave like it, because installed copies update by
; running this file: Tauri's updater plugin and the Go shell's updater both start it with `/P /UPDATE /R /ARGS ...`.
; So it is adapted from tauri-bundler 2.10.5, src/bundle/windows/nsis/installer.nsi (MIT or Apache-2.0, Copyright (c)
; the Tauri Programme within The Commons Conservancy), as rendered for this app's tauri.conf.json (productName Scriobh,
; identifier app.scriobh, no publisher so the manufacturer is "scriobh", installMode currentUser, webviewInstallMode
; skip, the default lzma compression and English), and keeps from it:
;   - a per-user install with no elevation, into the folder the last install used (HKCU\Software\scriobh\Scriobh),
;     else %LOCALAPPDATA%\Scriobh, overwriting the files in place;
;   - the same files (scriobh-desktop.exe, scriobh-desktop-server.exe beside it, uninstall.exe), the same uninstall key
;     and values, the same Start menu and desktop shortcuts (with the AppUserModelID app.scriobh), the scriobh: scheme
;     and the .md, .markdown and .epub associations;
;   - the switches: /S silent, /P passive, /UPDATE (no shortcuts made or removed), /NS (no shortcuts), and /R with
;     /ARGS (start the app afterwards with those arguments, in silent and passive installs; the arguments are handed
;     on as written, where Tauri's template mangled quoted ones, see .onInstSuccess);
;   - closing a running app first, through Restart Manager.
; What it leaves out: WebView2 (Tauri's was built with webviewInstallMode "skip": nothing is downloaded or installed),
; the WiX-migration and reinstall pages (there never was an .msi; an install always overwrites in place), the
; downgrade check (Tauri's default allowDowngrades is true, so it never refused one), the language selector, and the
; uninstaller's "delete app data" box (it only ever deleted the webview's and the shell's folders under app.scriobh,
; never the writing in %AppData%\Scriobh). Nothing here touches %AppData%\Scriobh.

Unicode true
ManifestDPIAware true
ManifestDPIAwareness PerMonitorV2
SetCompressor /SOLID lzma

!include MUI2.nsh
!include FileFunc.nsh
!include WordFunc.nsh
!include LogicLib.nsh
!include x64.nsh
!include "Win\COM.nsh"
!include "Win\Propkey.nsh"
!include "Win\RestartManager.nsh"

!macro Require NAME
  !ifndef ${NAME}
    !error "${NAME} is not defined: build-windows.sh passes it (makensis -D${NAME}=...)"
  !endif
!macroend
!insertmacro Require VERSION
!insertmacro Require VERSIONWITHBUILD
!insertmacro Require SRCDIR
!insertmacro Require OUTFILE
!insertmacro Require ICON
!insertmacro Require LICENSE
!insertmacro Require ESTIMATEDSIZE

!define PRODUCTNAME "Scriobh"
!define MANUFACTURER "scriobh"
!define BUNDLEID "app.scriobh"
!define MAINBINARYNAME "scriobh-desktop"
!define SERVERBINARY "scriobh-desktop-server.exe"
!define COPYRIGHT "Copyright (c) 2026 Christopher Rueber"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${PRODUCTNAME}"
!define MANUKEY "Software\${MANUFACTURER}"
!define MANUPRODUCTKEY "${MANUKEY}\${PRODUCTNAME}"
!define SCHEME "scriobh"
!define RUNKEY "Software\Microsoft\Windows\CurrentVersion\Run"

!include "helpers.nsh"

Var PassiveMode
Var UpdateMode
Var NoShortcutMode

Name "${PRODUCTNAME}"
BrandingText "${COPYRIGHT}"
OutFile "${OUTFILE}"
RequestExecutionLevel user

; Not the install folder: .onInit sets it, unless /D= gave one. NSIS appends the product name in the folder page.
!define PLACEHOLDER_INSTALL_DIR "placeholder\${PRODUCTNAME}"
InstallDir "${PLACEHOLDER_INSTALL_DIR}"

VIProductVersion "${VERSIONWITHBUILD}"
VIAddVersionKey "ProductName" "${PRODUCTNAME}"
VIAddVersionKey "FileDescription" "${PRODUCTNAME}"
VIAddVersionKey "LegalCopyright" "${COPYRIGHT}"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"

!define MUI_ICON "${ICON}"
!define MUI_UNICON "${ICON}"

; ---- Pages. A passive install shows only the progress page; a silent one shows nothing.
!define MUI_PAGE_CUSTOMFUNCTION_PRE SkipIfPassive
!insertmacro MUI_PAGE_WELCOME
!define MUI_PAGE_CUSTOMFUNCTION_PRE SkipIfPassive
!insertmacro MUI_PAGE_LICENSE "${LICENSE}"
!define MUI_PAGE_CUSTOMFUNCTION_PRE SkipIfPassive
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
; The finish page keeps the progress page's details on screen, offers a desktop shortcut and starting the app.
!define MUI_FINISHPAGE_NOAUTOCLOSE
!define MUI_FINISHPAGE_SHOWREADME
!define MUI_FINISHPAGE_SHOWREADME_TEXT "$(createDesktop)"
!define MUI_FINISHPAGE_SHOWREADME_FUNCTION CreateDesktopShortcut
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_FUNCTION RunMainBinary
!define MUI_PAGE_CUSTOMFUNCTION_PRE SkipIfPassive
!insertmacro MUI_PAGE_FINISH

!define MUI_PAGE_CUSTOMFUNCTION_PRE un.SkipIfPassive
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"
LangString createDesktop ${LANG_ENGLISH} "Create desktop shortcut"
LangString appRunning ${LANG_ENGLISH} "${PRODUCTNAME} is running! Please close it first then try again."
LangString appRunningOkKill ${LANG_ENGLISH} "${PRODUCTNAME} is running!$\nClick OK to kill it"
LangString failedToKillApp ${LANG_ENGLISH} "Failed to kill ${PRODUCTNAME}. Please close it first then try again"
LangString noPermissionToCloseApp ${LANG_ENGLISH} "${PRODUCTNAME} is running with permissions the installer does not have, so it cannot be closed automatically. Please close it first then try again."

; ---- Install

Function .onInit
  ${GetOptions} $CMDLINE "/P" $PassiveMode
  ${IfNot} ${Errors}
    StrCpy $PassiveMode 1
  ${EndIf}
  ${GetOptions} $CMDLINE "/NS" $NoShortcutMode
  ${IfNot} ${Errors}
    StrCpy $NoShortcutMode 1
  ${EndIf}
  ${GetOptions} $CMDLINE "/UPDATE" $UpdateMode
  ${IfNot} ${Errors}
    StrCpy $UpdateMode 1
  ${EndIf}

  !insertmacro SetContext

  ${If} $INSTDIR == "${PLACEHOLDER_INSTALL_DIR}"
    StrCpy $INSTDIR "$LOCALAPPDATA\${PRODUCTNAME}"
    ; The folder of the install this one replaces, wherever the person put it.
    ReadRegStr $4 SHCTX "${MANUPRODUCTKEY}" ""
    ${If} $4 != ""
      StrCpy $INSTDIR $4
    ${EndIf}
  ${EndIf}
FunctionEnd

Section Install
  SetOutPath $INSTDIR

  !insertmacro CheckIfAppIsRunning

  File "/oname=${MAINBINARYNAME}.exe" "${SRCDIR}\${MAINBINARYNAME}.exe"
  File "/oname=${SERVERBINARY}" "${SRCDIR}\${SERVERBINARY}"

  ; File associations, each as tauri.conf.json names it (no description, so "<EXT> File").
  !insertmacro APP_ASSOCIATE "md" "Markdown document" "MD File" "$\"$INSTDIR\${MAINBINARYNAME}.exe$\",0" "Open with ${PRODUCTNAME}" "$\"$INSTDIR\${MAINBINARYNAME}.exe$\" $\"%1$\""
  !insertmacro APP_ASSOCIATE "markdown" "Markdown document" "MARKDOWN File" "$\"$INSTDIR\${MAINBINARYNAME}.exe$\",0" "Open with ${PRODUCTNAME}" "$\"$INSTDIR\${MAINBINARYNAME}.exe$\" $\"%1$\""
  !insertmacro APP_ASSOCIATE "epub" "EPUB book" "EPUB File" "$\"$INSTDIR\${MAINBINARYNAME}.exe$\",0" "Open with ${PRODUCTNAME}" "$\"$INSTDIR\${MAINBINARYNAME}.exe$\" $\"%1$\""
  !insertmacro UPDATEFILEASSOC

  ; The scriobh: scheme.
  WriteRegStr SHCTX "Software\Classes\${SCHEME}" "URL Protocol" ""
  WriteRegStr SHCTX "Software\Classes\${SCHEME}" "" "URL:${BUNDLEID} protocol"
  WriteRegStr SHCTX "Software\Classes\${SCHEME}\DefaultIcon" "" "$\"$INSTDIR\${MAINBINARYNAME}.exe$\",0"
  WriteRegStr SHCTX "Software\Classes\${SCHEME}\shell\open\command" "" "$\"$INSTDIR\${MAINBINARYNAME}.exe$\" $\"%1$\""

  WriteUninstaller "$INSTDIR\uninstall.exe"

  ; Where this install is, for the next one.
  WriteRegStr SHCTX "${MANUPRODUCTKEY}" "" $INSTDIR

  ; Installed apps (Programs and Features): the key and values Tauri's installer writes, so there is one Scriobh.
  WriteRegStr SHCTX "${UNINSTKEY}" "MainBinaryName" "${MAINBINARYNAME}.exe"
  WriteRegStr SHCTX "${UNINSTKEY}" "DisplayName" "${PRODUCTNAME}"
  WriteRegStr SHCTX "${UNINSTKEY}" "DisplayIcon" "$\"$INSTDIR\${MAINBINARYNAME}.exe$\""
  WriteRegStr SHCTX "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr SHCTX "${UNINSTKEY}" "Publisher" "${MANUFACTURER}"
  WriteRegStr SHCTX "${UNINSTKEY}" "InstallLocation" "$\"$INSTDIR$\""
  WriteRegStr SHCTX "${UNINSTKEY}" "UninstallString" "$\"$INSTDIR\uninstall.exe$\""
  WriteRegDWORD SHCTX "${UNINSTKEY}" "NoModify" "1"
  WriteRegDWORD SHCTX "${UNINSTKEY}" "NoRepair" "1"
  ; As Tauri's: the size of uninstall.exe (the mask matches only it) plus the programs', in KB.
  ${GetSize} "$INSTDIR" "/M=uninstall.exe /S=0K /G=0" $0 $1 $2
  IntOp $0 $0 + ${ESTIMATEDSIZE}
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD SHCTX "${UNINSTKEY}" "EstimatedSize" "$0"

  Call CreateStartMenuShortcut
  ; A silent or passive install has no finish page, so its desktop shortcut is made here.
  ${If} $PassiveMode = 1
  ${OrIf} ${Silent}
    Call CreateDesktopShortcut
  ${EndIf}

  ${If} $PassiveMode = 1
    SetAutoClose true
  ${EndIf}
SectionEnd

; /R starts the app once a silent or passive install has finished, with what follows /ARGS (an interactive install
; has the finish page's box instead). The installer runs as the person, never elevated, so the app does too.
; Both updaters put /ARGS last and quote each argument by Windows' rules (escape_nsis_current_exe_arg in the plugin,
; escapeNSISArg in desktop/shell/update/install), so the rest of the command line after "/ARGS " is handed on as it
; is. Tauri's template read it with GetOptions instead, which strips the quotes of the first argument and keeps the
; others' (seen under Wine: "C:\my notes.md" reached the app as two arguments, and a second argument was mangled).
Function .onInstSuccess
  ${If} $PassiveMode = 1
  ${OrIf} ${Silent}
    ${GetOptions} $CMDLINE "/R" $R0
    ${IfNot} ${Errors}
      ${GetParameters} $R1
      ClearErrors
      ${WordFind} "$R1" "/ARGS" "E+1}" $R0
      ${If} ${Errors}
        StrCpy $R0 ""
      ${EndIf}
      ; WordFind leaves the space that followed /ARGS.
      StrCpy $R2 $R0 1
      ${If} $R2 == " "
        StrCpy $R0 $R0 "" 1
      ${EndIf}
      Exec '"$INSTDIR\${MAINBINARYNAME}.exe" $R0'
    ${EndIf}
  ${EndIf}
FunctionEnd

Function RunMainBinary
  Exec '"$INSTDIR\${MAINBINARYNAME}.exe"'
FunctionEnd

Function SkipIfPassive
  ${IfThen} $PassiveMode = 1 ${|} Abort ${|}
FunctionEnd

; Start menu: Programs\Scriobh.lnk (no folder: tauri.conf.json sets no startMenuFolder). Not in an update, which keeps
; the person's own shortcuts as they are, nor with /NS.
Function CreateStartMenuShortcut
  ${If} $UpdateMode = 1
  ${OrIf} $NoShortcutMode = 1
    Return
  ${EndIf}
  CreateShortcut "$SMPROGRAMS\${PRODUCTNAME}.lnk" "$INSTDIR\${MAINBINARYNAME}.exe"
  !insertmacro SetLnkAppUserModelId "$SMPROGRAMS\${PRODUCTNAME}.lnk"
FunctionEnd

Function CreateDesktopShortcut
  ${If} $UpdateMode = 1
  ${OrIf} $NoShortcutMode = 1
    Return
  ${EndIf}
  CreateShortcut "$DESKTOP\${PRODUCTNAME}.lnk" "$INSTDIR\${MAINBINARYNAME}.exe"
  !insertmacro SetLnkAppUserModelId "$DESKTOP\${PRODUCTNAME}.lnk"
FunctionEnd

; ---- Uninstall. Tauri's installer runs an earlier install's uninstaller with /P, /UPDATE and _?=<folder> when the
; person chooses "uninstall before installing", and reads its exit code, so this one honours the same switches.

Function un.onInit
  !insertmacro SetContext
  ${GetOptions} $CMDLINE "/P" $PassiveMode
  ${IfNot} ${Errors}
    StrCpy $PassiveMode 1
  ${EndIf}
  ${GetOptions} $CMDLINE "/UPDATE" $UpdateMode
  ${IfNot} ${Errors}
    StrCpy $UpdateMode 1
  ${EndIf}
FunctionEnd

Function un.SkipIfPassive
  ${IfThen} $PassiveMode = 1 ${|} Abort ${|}
FunctionEnd

Section Uninstall
  !insertmacro CheckIfAppIsRunning

  Delete "$INSTDIR\${MAINBINARYNAME}.exe"
  Delete "$INSTDIR\${SERVERBINARY}"

  !insertmacro APP_UNASSOCIATE "md" "Markdown document"
  !insertmacro APP_UNASSOCIATE "markdown" "Markdown document"
  !insertmacro APP_UNASSOCIATE "epub" "EPUB book"
  !insertmacro UPDATEFILEASSOC

  ; The scheme, only while it still opens this install.
  ReadRegStr $R7 SHCTX "Software\Classes\${SCHEME}\shell\open\command" ""
  ${If} $R7 == "$\"$INSTDIR\${MAINBINARYNAME}.exe$\" $\"%1$\""
    DeleteRegKey SHCTX "Software\Classes\${SCHEME}"
  ${EndIf}

  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"

  ; Shortcuts, only those that point at this install, and not in an update.
  ${If} $UpdateMode <> 1
    !insertmacro DeleteAppUserModelId
    !insertmacro RemoveShortcutIfOurs "$SMPROGRAMS\${PRODUCTNAME}\${PRODUCTNAME}.lnk"
    RMDir "$SMPROGRAMS\${PRODUCTNAME}"
    !insertmacro RemoveShortcutIfOurs "$SMPROGRAMS\${PRODUCTNAME}.lnk"
    !insertmacro RemoveShortcutIfOurs "$DESKTOP\${PRODUCTNAME}.lnk"
  ${EndIf}

  DeleteRegKey HKCU "${UNINSTKEY}"

  ; A start-at-login entry, if one was ever made, outlives an update but not an uninstall.
  ${If} $UpdateMode <> 1
    DeleteRegValue HKCU "${RUNKEY}" "${PRODUCTNAME}"
  ${EndIf}

  ${If} $PassiveMode = 1
  ${OrIf} $UpdateMode = 1
    SetAutoClose true
  ${EndIf}
SectionEnd
