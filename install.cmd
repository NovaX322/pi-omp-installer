@echo off
setlocal

rem Pi/OMP Installer bootstrap. All changes are scoped to this PowerShell process.
powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%~dp0installer.ps1" %*
set "exitCode=%ERRORLEVEL%"
endlocal & exit /b %exitCode%
