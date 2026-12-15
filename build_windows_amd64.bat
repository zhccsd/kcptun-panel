@echo off
setlocal
cd /d "%~dp0"

set GOOS=windows
set GOARCH=amd64

go build -trimpath -ldflags="-s -w" -o kcptun-panel.exe .
if errorlevel 1 (
    echo Build failed.
    exit /b 1
)

echo Built kcptun-panel.exe
endlocal
