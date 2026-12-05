@echo off
setlocal
cd /d "%~dp0"
title CompeManage - Development

where pwsh.exe >nul 2>nul
if errorlevel 1 (
    echo ERROR: PowerShell 7 pwsh.exe was not found in PATH.
    echo Install PowerShell 7, then run this file again.
    pause
    exit /b 1
)

pwsh.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%~dp0start-dev.ps1"
set "STARTUP_EXIT=%ERRORLEVEL%"
if not "%STARTUP_EXIT%"=="0" (
    echo.
    echo Development startup failed. Review the error above.
    pause
)

endlocal & exit /b %STARTUP_EXIT%