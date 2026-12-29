; Installs KEYZ for the current user only: no administrator rights, no service.
; makensis -DVERSION=0.11.0 -DFILE_VERSION=0.11.0.0 -DOUTPUT=setup.exe installer.nsi
Unicode true
ManifestDPIAware true
SetCompressor /SOLID lzma
RequestExecutionLevel user
AllowSkipFiles off

!include MUI2.nsh
!include FileFunc.nsh
!define NAME "KEYZ Elite 400"
!define UNINSTALL "Software\Microsoft\Windows\CurrentVersion\Uninstall\keyz-elite-400"

Name "${NAME}"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\${NAME}"
VIProductVersion "${FILE_VERSION}"
VIAddVersionKey ProductName "${NAME}"
VIAddVersionKey FileDescription "${NAME} setup"
VIAddVersionKey FileVersion "${VERSION}"
VIAddVersionKey LegalCopyright "Apache License 2.0"

!define MUI_ICON "${ICON}"
!define MUI_UNICON "${ICON}"
!define MUI_FINISHPAGE_RUN "$INSTDIR\keyz-desktop.exe"
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE English
!insertmacro MUI_LANGUAGE French

LangString InUse ${LANG_ENGLISH} "KEYZ is running. Close it, then try again."
LangString InUse ${LANG_FRENCH} "KEYZ est ouvert. Fermez-le, puis recommencez."
LangString Busy ${LANG_ENGLISH} "KEYZ is already being installed or removed."
LangString Busy ${LANG_FRENCH} "KEYZ est déjà en cours d’installation ou de désinstallation."
LangString Failed ${LANG_ENGLISH} "Some files could not be changed. Close KEYZ, then try again."
LangString Failed ${LANG_FRENCH} "Des fichiers n’ont pas pu être modifiés. Fermez KEYZ, puis recommencez."
LangString Kept ${LANG_ENGLISH} "Lighting backups are kept in $LOCALAPPDATA\keyz-elite-400"
LangString Kept ${LANG_FRENCH} "Les sauvegardes d’éclairage sont conservées dans $LOCALAPPDATA\keyz-elite-400"

; Windows releases the mutex when the installer or uninstaller ends.
!macro RunAlone
  System::Call 'kernel32::CreateMutex(p 0, i 0, t "keyz-elite-400-setup") p .r1 ?e'
  Pop $0
  ${If} $0 <> 0
    SetErrorLevel 2
    MessageBox MB_OK|MB_ICONEXCLAMATION "$(Busy)" /SD IDOK
    Quit
  ${EndIf}
!macroend
Function .onInit
  !insertmacro RunAlone
FunctionEnd
Function un.onInit
  !insertmacro RunAlone
FunctionEnd

!define PROGRAM "$INSTDIR\keyz-desktop.exe"
!define CLI "$INSTDIR\keyz.exe"

!macro StopOnError MESSAGE
  ${If} ${Errors}
    SetErrorLevel 2
    MessageBox MB_OK|MB_ICONEXCLAMATION "${MESSAGE}" /SD IDOK
    Abort
  ${EndIf}
!macroend

!macro SetAside FILE
  ${If} ${FileExists} "${FILE}"
    Delete "${FILE}.old"
    Rename "${FILE}" "${FILE}.old"
  ${EndIf}
!macroend

; Windows refuses to open a running program for writing.
!macro CheckNotRunning FILE
  ${If} ${FileExists} "${FILE}.old"
    FileOpen $0 "${FILE}.old" a
    FileClose $0
  ${EndIf}
!macroend

; Once set aside, the programs can no longer be started, so the check stays true.
!macro SetProgramsAside
  ClearErrors
  !insertmacro SetAside "${PROGRAM}"
  !insertmacro SetAside "${CLI}"
  !insertmacro CheckNotRunning "${PROGRAM}"
  !insertmacro CheckNotRunning "${CLI}"
  !insertmacro StopOnError "$(InUse)"
!macroend

!macro PutBack FILE
  ${If} ${FileExists} "${FILE}.old"
    Delete "${FILE}"
    Rename "${FILE}.old" "${FILE}"
  ${EndIf}
!macroend

; Any failure or cancellation brings both previous programs back.
Function .onInstFailed
  !insertmacro PutBack "${PROGRAM}"
  !insertmacro PutBack "${CLI}"
FunctionEnd
Function un.onUninstFailed
  !insertmacro PutBack "${PROGRAM}"
  !insertmacro PutBack "${CLI}"
FunctionEnd

Section
  !insertmacro SetProgramsAside
  SetOutPath "$INSTDIR"
  ClearErrors
  File /oname=LICENSE.txt "../../LICENSE"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  File "${BIN}/keyz.exe"
  ; Last: the shortcut can start it at once, and it could then not be put back.
  File "${BIN}/keyz-desktop.exe"
  !insertmacro StopOnError "$(Failed)"
  Delete "${PROGRAM}.old"
  Delete "${CLI}.old"
  CreateShortcut "$SMPROGRAMS\${NAME}.lnk" "$INSTDIR\keyz-desktop.exe"
  WriteRegStr HKCU "${UNINSTALL}" DisplayName "${NAME}"
  WriteRegStr HKCU "${UNINSTALL}" DisplayVersion "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL}" DisplayIcon "$INSTDIR\keyz-desktop.exe"
  WriteRegStr HKCU "${UNINSTALL}" Publisher "${NAME} contributors"
  WriteRegStr HKCU "${UNINSTALL}" UninstallString '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL}" QuietUninstallString '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTALL}" NoModify 1
  WriteRegDWORD HKCU "${UNINSTALL}" NoRepair 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  WriteRegDWORD HKCU "${UNINSTALL}" EstimatedSize $0
SectionEnd

Section Uninstall
  !insertmacro SetProgramsAside
  ClearErrors
  Delete "${PROGRAM}.old"
  Delete "${CLI}.old"
  !insertmacro StopOnError "$(Failed)"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${NAME}.lnk"
  DeleteRegKey HKCU "${UNINSTALL}"
  DetailPrint "$(Kept)"
SectionEnd
