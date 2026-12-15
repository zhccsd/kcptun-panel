@echo off
setlocal
cd /d "%~dp0"

set GOOS=linux
set GOARCH=amd64

go build -trimpath -ldflags="-s -w" -o kcptun-panel .
if errorlevel 1 (
    echo Build failed.
    exit /b 1
)

echo Built kcptun-panel
endlocal
