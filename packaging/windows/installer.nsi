; 由 scripts/installers.py 传入路径和目标架构，不自动注册为默认 PDF 阅读器。
Unicode true
!include "MUI2.nsh"
!include "x64.nsh"
!include "LogicLib.nsh"
Name "OFD / PDF 转换器"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\ofd-pdf-converter"
InstallDirRegKey HKCU "Software\zc310\ofd-pdf-converter" "InstallDir"
RequestExecutionLevel user
SetCompressor /SOLID lzma
!define MUI_ICON "${ICON}"
!define MUI_UNICON "${ICON}"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\ofd-pdf-converter.exe"
!define MUI_FINISHPAGE_RUN_NOTCHECKED
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "${PAYLOAD}/LICENSE"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

Function .onInit
!if "${ARCH}" == "arm64"
  ${IfNot} ${IsNativeARM64}
    MessageBox MB_ICONSTOP "此安装包需要 Windows ARM64。"
    Abort
  ${EndIf}
!else
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP "此安装包需要 64 位 Windows。"
    Abort
  ${EndIf}
!endif
FunctionEnd

Section "安装"
  SetShellVarContext current
  SetOutPath "$INSTDIR"
  ; 不删除旧安装目录，避免丢失用户误放在目录内的文档。
  File /r "${PAYLOAD}/*"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateDirectory "$SMPROGRAMS\OFD PDF Converter"
  CreateShortcut "$SMPROGRAMS\OFD PDF Converter\OFD PDF Converter.lnk" "$INSTDIR\ofd-pdf-converter.exe"
  CreateShortcut "$SMPROGRAMS\OFD PDF Converter\卸载.lnk" "$INSTDIR\Uninstall.exe"
  CreateShortcut "$DESKTOP\OFD PDF Converter.lnk" "$INSTDIR\ofd-pdf-converter.exe"
  WriteRegStr HKCU "Software\zc310\ofd-pdf-converter" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\ofd-pdf-converter" "DisplayName" "OFD / PDF 转换器"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\ofd-pdf-converter" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\ofd-pdf-converter" "Publisher" "zc310"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\ofd-pdf-converter" "URLInfoAbout" "https://github.com/zc310/ofd-pdf-converter"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\ofd-pdf-converter" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\ofd-pdf-converter" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\ofd-pdf-converter" "DisplayIcon" "$INSTDIR\ofd-pdf-converter.exe"
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\ofd-pdf-converter" "NoModify" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\ofd-pdf-converter" "NoRepair" 1
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  SetOutPath "$TEMP"
  ; 只删除包内已知文件，不递归删除整个安装目录。
  !include "${UNINSTALL_FILES}"
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$DESKTOP\OFD PDF Converter.lnk"
  Delete "$SMPROGRAMS\OFD PDF Converter\OFD PDF Converter.lnk"
  Delete "$SMPROGRAMS\OFD PDF Converter\卸载.lnk"
  RMDir "$SMPROGRAMS\OFD PDF Converter"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "Software\zc310\ofd-pdf-converter"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\ofd-pdf-converter"
SectionEnd
