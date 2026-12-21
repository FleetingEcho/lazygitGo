@echo off
setlocal EnableExtensions DisableDelayedExpansion
pushd "%~dp0" || exit /b 1
where.exe go.exe >nul 2>&1 || (
    echo Install Go 1.27.3 from https://go.dev/dl/ and reopen your terminal.
    popd
    if "%~1"=="" if not defined CI pause
    exit /b 1
)
go.exe run ./scripts/winmake %*
set "result=%errorlevel%"
popd
if not "%result%"=="0" if "%~1"=="" if not defined CI pause
exit /b %result%
