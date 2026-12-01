; Helpers for installer.nsi. Every macro here is adapted from tauri-bundler 2.10.5, src/bundle/windows/nsis/utils.nsh
; and FileAssociation.nsh (MIT or Apache-2.0, Copyright (c) the Tauri Programme within The Commons Conservancy;
; FileAssociation.nsh is from https://gist.github.com/nikku/281d0ef126dbc215dd58bfd5b3a5cd5b, by Saivert and Nikku).
; They write the same registry values and shortcuts as the Tauri installer, so that an install made by either one is
; read, updated and removed by the other. What differs from Tauri's: no nsis_tauri_utils plugin (its messages are
; plain language strings here), and the server beside the app is waited for after the app is closed.

; The shell and registry context: the current user's, and the 64-bit registry view on 64-bit Windows.
!macro SetContext
  SetShellVarContext current
  ${If} ${RunningX64}
    SetRegView 64
  ${EndIf}
!macroend

!define /ifndef ERROR_MORE_DATA 234

; Closes the app if it is running, as Tauri's CheckIfAppIsRunning does: Restart Manager finds the processes that have
; the app's program open and shuts them down (the person is asked first, unless the install is silent or passive).
; Then the server, which stops by itself when the app's end closes its standard input, is given up to 15 seconds
; (the app allows it 10) before Restart Manager is asked to end it too.
!macro CheckIfAppIsRunning
  !define UniqueID ${__LINE__}

  !insertmacro RestartManager_StartSession $R0
  ${If} $R0 != ""
    !insertmacro RestartManager_RegisterFile $R0 "$INSTDIR\${MAINBINARYNAME}.exe"
    ${If} $0 = 0
      System::Call 'RSTRTMGR::RmGetList(p R0, *i .r1, *i .r2, p 0, *i .r3) i .r0'
      ; ERROR_SUCCESS: nothing running; ERROR_MORE_DATA: something is.
      ${If} $0 = ${ERROR_MORE_DATA}
        ; The installer may not shut the app down (the app runs elevated, for one): ask the person to close it.
        IntOp $0 $3 & ${RmRebootReasonPermissionDenied}
        ${If} $0 <> 0
          StrCpy $R1 "$(noPermissionToCloseApp)"
          Goto kill_failed_${UniqueID}
        ${EndIf}
        IfSilent kill_${UniqueID} 0
        ${IfThen} $PassiveMode != 1 ${|} MessageBox MB_OKCANCEL "$(appRunningOkKill)" IDOK kill_${UniqueID} IDCANCEL cancel_${UniqueID} ${|}
        kill_${UniqueID}:
          System::Call 'RSTRTMGR::RmShutdown(p R0, i ${RmForceShutdown}, p 0) i .r0'
          ${If} $0 = 0
            Goto app_check_done_${UniqueID}
          ${EndIf}
          StrCpy $R1 "$(failedToKillApp)"
        kill_failed_${UniqueID}:
          !insertmacro RestartManager_EndSession $R0
          IfSilent 0 +3
            SetErrorLevel 2
            Abort
          Abort $R1
        cancel_${UniqueID}:
          !insertmacro RestartManager_EndSession $R0
          Abort "$(appRunning)"
        app_check_done_${UniqueID}:
      ${EndIf}
    ${EndIf}
    !insertmacro RestartManager_EndSession $R0
  ${EndIf}

  ; The server. A running program's file cannot be opened for writing, so that is the test.
  ${If} ${FileExists} "$INSTDIR\${SERVERBINARY}"
    StrCpy $R2 0
    server_wait_${UniqueID}:
      ClearErrors
      FileOpen $R3 "$INSTDIR\${SERVERBINARY}" a
      ${IfNot} ${Errors}
        FileClose $R3
        Goto server_done_${UniqueID}
      ${EndIf}
      IntOp $R2 $R2 + 1
      ${If} $R2 < 30
        Sleep 500
        Goto server_wait_${UniqueID}
      ${EndIf}
    !insertmacro RestartManager_StartSession $R0
    ${If} $R0 != ""
      !insertmacro RestartManager_RegisterFile $R0 "$INSTDIR\${SERVERBINARY}"
      System::Call 'RSTRTMGR::RmGetList(p R0, *i .r1, *i .r2, p 0, *i .r3) i .r0'
      ${If} $0 = ${ERROR_MORE_DATA}
        System::Call 'RSTRTMGR::RmShutdown(p R0, i ${RmForceShutdown}, p 0) i .r0'
      ${EndIf}
      !insertmacro RestartManager_EndSession $R0
    ${EndIf}
    server_done_${UniqueID}:
  ${EndIf}

  !undef UniqueID
!macroend

; Sets the AppUserModelID (the bundle identifier) on a shortcut, as Tauri's installer does.
!macro SetLnkAppUserModelId shortcut
  !insertmacro ComHlpr_CreateInProcInstance ${CLSID_ShellLink} ${IID_IShellLink} r0 ""
  ${If} $0 P<> 0
    ${IUnknown::QueryInterface} $0 '("${IID_IPersistFile}",.r1)'
    ${If} $1 P<> 0
      ${IPersistFile::Load} $1 '("${shortcut}", ${STGM_READWRITE})'
      ${IUnknown::QueryInterface} $0 '("${IID_IPropertyStore}",.r2)'
      ${If} $2 P<> 0
        System::Call 'Oleaut32::SysAllocString(w "${BUNDLEID}") i.r3'
        System::Call '*${SYSSTRUCT_PROPERTYKEY}(${PKEY_AppUserModel_ID})p.r4'
        System::Call '*${SYSSTRUCT_PROPVARIANT}(${VT_BSTR},,&i4 $3)p.r5'
        ${IPropertyStore::SetValue} $2 '($4,$5)'
        System::Call 'Oleaut32::SysFreeString($3)'
        System::Free $4
        System::Free $5
        ${IPropertyStore::Commit} $2 ""
        ${IUnknown::Release} $2 ""
        ${IPersistFile::Save} $1 '("${shortcut}",1)'
      ${EndIf}
      ${IUnknown::Release} $1 ""
    ${EndIf}
    ${IUnknown::Release} $0 ""
  ${EndIf}
!macroend

; Deletes the jump list and recent destinations kept for the AppUserModelID.
!macro DeleteAppUserModelId
  !insertmacro ComHlpr_CreateInProcInstance ${CLSID_DestinationList} ${IID_ICustomDestinationList} r1 ""
  ${If} $1 P<> 0
    ${ICustomDestinationList::DeleteList} $1 '("${BUNDLEID}")'
    ${IUnknown::Release} $1 ""
  ${EndIf}
  !insertmacro ComHlpr_CreateInProcInstance ${CLSID_ApplicationDestinations} ${IID_IApplicationDestinations} r1 ""
  ${If} $1 P<> 0
    ${IApplicationDestinations::SetAppID} $1 '("${BUNDLEID}")i.r0'
    ${If} $0 >= 0
      ${IApplicationDestinations::RemoveAllDestinations} $1 ''
    ${EndIf}
    ${IUnknown::Release} $1 ""
  ${EndIf}
!macroend

; Unpins a shortcut from the Start menu and the taskbar (https://stackoverflow.com/a/42816728/16993372).
!macro UnpinShortcut shortcut
  !insertmacro ComHlpr_CreateInProcInstance ${CLSID_StartMenuPin} ${IID_IStartMenuPinnedList} r0 ""
  ${If} $0 P<> 0
    System::Call 'SHELL32::SHCreateItemFromParsingName(ws, p0, g "${IID_IShellItem}", *p0r1)' "${shortcut}"
    ${If} $1 P<> 0
      ${IStartMenuPinnedList::RemoveFromList} $0 '(r1)'
      ${IUnknown::Release} $1 ""
    ${EndIf}
    ${IUnknown::Release} $0 ""
  ${EndIf}
!macroend

!define /ifndef MAX_PATH 260
!define /ifndef SLGP_RAWPATH 0x4

; Pushes 1 when the shortcut points at target, else 0. Changes $0 to $3.
!macro IsShortcutTarget shortcut target
  StrCpy $3 0
  !insertmacro ComHlpr_CreateInProcInstance ${CLSID_ShellLink} ${IID_IShellLink} r0 ""
  ${If} $0 P<> 0
    ${IUnknown::QueryInterface} $0 '("${IID_IPersistFile}", .r1)'
    ${If} $1 P<> 0
      ${IPersistFile::Load} $1 '("${shortcut}", ${STGM_READ})'
      System::Alloc MAX_PATH
      Pop $2
      ${IShellLink::GetPath} $0 '(.r2, ${MAX_PATH}, 0, ${SLGP_RAWPATH})'
      ${If} $2 == "${target}"
        StrCpy $3 1
      ${EndIf}
      System::Free $2
      ${IUnknown::Release} $1 ""
    ${EndIf}
    ${IUnknown::Release} $0 ""
  ${EndIf}
  Push $3
!macroend

; Removes a shortcut that points at the app (and its pins), and leaves any other alone.
!macro RemoveShortcutIfOurs shortcut
  !insertmacro IsShortcutTarget "${shortcut}" "$INSTDIR\${MAINBINARYNAME}.exe"
  Pop $0
  ${If} $0 = 1
    !insertmacro UnpinShortcut "${shortcut}"
    Delete "${shortcut}"
  ${EndIf}
!macroend

; A file association, per user (SHELL_CONTEXT is SHCTX): the extension's earlier class is kept beside it as
; <class>_backup, and put back on uninstall. Unlike Tauri's macro, an extension that is already this app's keeps the
; backup it has: Tauri's wrote the app's own class into it on every update, so that an uninstall afterwards left the
; extension pointing at a class that no longer exists.
!macro APP_ASSOCIATE EXT FILECLASS DESCRIPTION ICON COMMANDTEXT COMMAND
  ReadRegStr $R0 SHELL_CONTEXT "Software\Classes\.${EXT}" ""
  ${If} $R0 != "${FILECLASS}"
    WriteRegStr SHELL_CONTEXT "Software\Classes\.${EXT}" "${FILECLASS}_backup" "$R0"
  ${EndIf}
  WriteRegStr SHELL_CONTEXT "Software\Classes\.${EXT}" "" "${FILECLASS}"
  WriteRegStr SHELL_CONTEXT "Software\Classes\${FILECLASS}" "" `${DESCRIPTION}`
  WriteRegStr SHELL_CONTEXT "Software\Classes\${FILECLASS}\DefaultIcon" "" `${ICON}`
  WriteRegStr SHELL_CONTEXT "Software\Classes\${FILECLASS}\shell" "" "open"
  WriteRegStr SHELL_CONTEXT "Software\Classes\${FILECLASS}\shell\open" "" `${COMMANDTEXT}`
  WriteRegStr SHELL_CONTEXT "Software\Classes\${FILECLASS}\shell\open\command" "" `${COMMAND}`
!macroend

!macro APP_UNASSOCIATE EXT FILECLASS
  ReadRegStr $R0 SHELL_CONTEXT "Software\Classes\.${EXT}" `${FILECLASS}_backup`
  WriteRegStr SHELL_CONTEXT "Software\Classes\.${EXT}" "" "$R0"
  DeleteRegKey SHELL_CONTEXT `Software\Classes\${FILECLASS}`
!macroend

; Tells Explorer that associations changed (Tauri's installer does not; it is harmless).
!macro UPDATEFILEASSOC
  System::Call "shell32::SHChangeNotify(i,i,i,i) (0x08000000, 0x1000, 0, 0)"
!macroend
