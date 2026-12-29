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
LangString Failed ${LANG_ENGLISH} "Some files could not be changed. Close KEYZ, then try again."
LangString Failed ${LANG_FRENCH} "Des fichiers n’ont pas pu être modifiés. Fermez KEYZ, puis recommencez."
LangString Kept ${LANG_ENGLISH} "Lighting backups are kept in $LOCALAPPDATA\keyz-elite-400"
LangString Kept ${LANG_FRENCH} "Les sauvegardes d’éclairage sont conservées dans $LOCALAPPDATA\keyz-elite-400"

; Windows refuses to open a running program for writing.
!macro StopIfRunning PROGRAM
  ${If} ${FileExists} "$INSTDIR\${PROGRAM}"
    ClearErrors
    FileOpen $0 "$INSTDIR\${PROGRAM}" a
    ${If} ${Errors}
      SetErrorLevel 2
      MessageBox MB_OK|MB_ICONEXCLAMATION "$(InUse)" /SD IDOK
      Abort
    ${EndIf}
    FileClose $0
  ${EndIf}
!macroend

; KEYZ may also start after the check above.
!macro StopOnError
  ${If} ${Errors}
    SetErrorLevel 2
    MessageBox MB_OK|MB_ICONEXCLAMATION "$(Failed)" /SD IDOK
    Abort
  ${EndIf}
!macroend

Section
  !insertmacro StopIfRunning keyz-desktop.exe
  !insertmacro StopIfRunning keyz.exe
  SetOutPath "$INSTDIR"
  ClearErrors
  File "${BIN}/keyz-desktop.exe"
  File "${BIN}/keyz.exe"
  File /oname=LICENSE.txt "../../LICENSE"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  !insertmacro StopOnError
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
  !insertmacro StopIfRunning keyz-desktop.exe
  !insertmacro StopIfRunning keyz.exe
  ClearErrors
  Delete "$INSTDIR\keyz-desktop.exe"
  Delete "$INSTDIR\keyz.exe"
  !insertmacro StopOnError
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${NAME}.lnk"
  DeleteRegKey HKCU "${UNINSTALL}"
  DetailPrint "$(Kept)"
SectionEnd
