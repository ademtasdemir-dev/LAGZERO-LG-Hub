; Installer für LAGZERO LG Hub Studio. Bauen: makensis -DPAKET=<Ordner> -DAUSGABE=<Datei.exe> installer.nsi
Unicode true
ManifestDPIAware true
!include "MUI2.nsh"
!include "FileFunc.nsh"
!define NAME "LAGZERO LG Hub Studio"
!define VERSION "1.5.0"
!define REG "Software\Microsoft\Windows\CurrentVersion\Uninstall\LAGZERO LG Hub Studio"
Name "${NAME}"
OutFile "${AUSGABE}"
InstallDir "$LOCALAPPDATA\Programs\${NAME}"
InstallDirRegKey HKCU "${REG}" "InstallLocation"
RequestExecutionLevel user
SetCompressor /SOLID lzma
BrandingText "LAGZERO LG Hub ${VERSION} · Adem Tasdemir"
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${NAME}"
VIAddVersionKey "FileDescription" "${NAME} Installer"
VIAddVersionKey "CompanyName" "Adem Tasdemir"
VIAddVersionKey "LegalCopyright" "© 2026 Adem Tasdemir"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
!define MUI_ICON "installer.ico"
!define MUI_UNICON "installer.ico"
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP "kopf.bmp"
!define MUI_HEADERIMAGE_UNBITMAP "kopf.bmp"
!define MUI_WELCOMEFINISHPAGE_BITMAP "seite.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "seite.bmp"
!define MUI_WELCOMEPAGE_TITLE "LAGZERO LG Hub Studio"
!define MUI_WELCOMEPAGE_TEXT "Dieses Programm richtet den LAGZERO LG Hub auf einem gerooteten LG-Fernseher ein.$\r$\n$\r$\nDazu gibt es einen Emulator: Damit probierst du alles am PC aus, auch ganz ohne Fernseher.$\r$\n$\r$\nAdministratorrechte sind nicht nötig. Am Fernseher ändert sich erst etwas, wenn du es im Programm anklickst."
!define MUI_FINISHPAGE_TITLE "Fertig"
!define MUI_FINISHPAGE_TEXT "LAGZERO LG Hub Studio ist installiert. Du findest es auf dem Desktop und im Startmenü."
!define MUI_FINISHPAGE_RUN "$INSTDIR\LAGZERO LG Hub Studio.exe"
!define MUI_FINISHPAGE_RUN_TEXT "LAGZERO LG Hub Studio jetzt starten"
!define MUI_FINISHPAGE_SHOWREADME "$INSTDIR\Anleitung.html"
!define MUI_FINISHPAGE_SHOWREADME_TEXT "Anleitung öffnen"
!define MUI_FINISHPAGE_SHOWREADME_NOTCHECKED
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "German"

; Läuft das Studio noch, lässt sich seine Datei nicht öffnen. Dann freundlich nachfragen statt halb zu überschreiben.
!macro Frei UN
Function ${UN}Frei
  nochmal:
  IfFileExists "$INSTDIR\LAGZERO LG Hub Studio.exe" 0 ok
  ClearErrors
  FileOpen $0 "$INSTDIR\LAGZERO LG Hub Studio.exe" a
  IfErrors 0 zu
  MessageBox MB_RETRYCANCEL|MB_ICONINFORMATION "LAGZERO LG Hub Studio läuft noch.$\r$\nBitte schließ es, warte kurz und klick auf „Wiederholen“." /SD IDCANCEL IDRETRY nochmal
  Abort
  zu:
  FileClose $0
  ok:
FunctionEnd
!macroend
!insertmacro Frei ""
!insertmacro Frei "un."

Section
  Call Frei
  SetOutPath "$INSTDIR"
  File "${PAKET}\LAGZERO LG Hub Studio.exe"
  File "${PAKET}\Anleitung.html"
  WriteUninstaller "$INSTDIR\Deinstallieren.exe"
  CreateShortcut "$DESKTOP\${NAME}.lnk" "$INSTDIR\LAGZERO LG Hub Studio.exe"
  CreateShortcut "$DESKTOP\LAGZERO LG Hub Emulator.lnk" "$INSTDIR\LAGZERO LG Hub Studio.exe" "emulator"
  CreateDirectory "$SMPROGRAMS\LAGZERO LG Hub"
  CreateShortcut "$SMPROGRAMS\LAGZERO LG Hub\LAGZERO LG Hub Emulator.lnk" "$INSTDIR\LAGZERO LG Hub Studio.exe" "emulator"
  CreateShortcut "$SMPROGRAMS\LAGZERO LG Hub\${NAME}.lnk" "$INSTDIR\LAGZERO LG Hub Studio.exe"
  CreateShortcut "$SMPROGRAMS\LAGZERO LG Hub\Anleitung.lnk" "$INSTDIR\Anleitung.html"
  WriteRegStr HKCU "${REG}" "DisplayName" "${NAME}"
  WriteRegStr HKCU "${REG}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${REG}" "Publisher" "Adem Tasdemir"
  WriteRegStr HKCU "${REG}" "DisplayIcon" "$INSTDIR\LAGZERO LG Hub Studio.exe"
  WriteRegStr HKCU "${REG}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${REG}" "UninstallString" '"$INSTDIR\Deinstallieren.exe"'
  WriteRegStr HKCU "${REG}" "QuietUninstallString" '"$INSTDIR\Deinstallieren.exe" /S'
  WriteRegDWORD HKCU "${REG}" "NoModify" 1
  WriteRegDWORD HKCU "${REG}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${REG}" "EstimatedSize" "$0"
SectionEnd

; Entfernt nur, was der Installer angelegt hat.
Section "Uninstall"
  Call un.Frei
  Delete "$INSTDIR\LAGZERO LG Hub Studio.exe"
  Delete "$INSTDIR\Anleitung.html"
  Delete "$INSTDIR\Deinstallieren.exe"
  RMDir "$INSTDIR"
  Delete "$DESKTOP\${NAME}.lnk"
  Delete "$DESKTOP\LAGZERO LG Hub Emulator.lnk"
  Delete "$SMPROGRAMS\LAGZERO LG Hub\LAGZERO LG Hub Emulator.lnk"
  Delete "$SMPROGRAMS\LAGZERO LG Hub\${NAME}.lnk"
  Delete "$SMPROGRAMS\LAGZERO LG Hub\Anleitung.lnk"
  RMDir "$SMPROGRAMS\LAGZERO LG Hub"
  DeleteRegKey HKCU "${REG}"
SectionEnd
