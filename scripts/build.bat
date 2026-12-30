@echo off
setlocal
chcp 65001 >nul
cd /d "%~dp0.."

echo [1/2] Building WebUI into web\dist...
call pnpm --dir web run build
if errorlevel 1 (
    echo WebUI build failed.
    exit /b 1
)

echo [2/2] Building single self-contained Go binary (embedded WebUI)...
if not exist "bin" mkdir "bin"
set "CGO_ENABLED=0"
go build -ldflags="-s -w" -o "bin\yukinoticer.exe" ./cmd/yukinoticer
if errorlevel 1 (
    echo Go build failed.
    exit /b 1
)

echo.
echo Build completed: bin\yukinoticer.exe
echo Run it directly and open http://127.0.0.1:8080 (no external web files required).
endlocal
