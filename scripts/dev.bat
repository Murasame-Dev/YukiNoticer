@echo off
setlocal
chcp 65001 >nul
cd /d "%~dp0.."

if not exist "configs\config.yaml" (
    if exist "configs\config.example.yaml" (
        copy /Y "configs\config.example.yaml" "configs\config.yaml" >nul
        echo [YukiNoticer] Created configs\config.yaml from configs\config.example.yaml
    )
)

set "API_ADDR=127.0.0.1:8080"
if exist "configs\config.yaml" (
    for /f "usebackq tokens=2 delims= " %%A in (`findstr /R "^  listen:" "configs\config.yaml"`) do (
        set "RAW_ADDR=%%~A"
    )
)
if defined RAW_ADDR (
    set "RAW_ADDR=%RAW_ADDR:"=%"
    set "API_ADDR=%RAW_ADDR:0.0.0.0:=127.0.0.1:%"
)
set "VITE_API_TARGET=http://%API_ADDR%"

echo Starting YukiNoticer zero-compile dev environment...
echo   Config File           : configs\config.yaml
echo   Backend Proxy Target  : %VITE_API_TARGET%
echo   WebUI (Vite HMR)      : http://localhost:5173
echo.

start "YukiNoticer-Backend" cmd /c "go run ./cmd/yukinoticer %*"

call pnpm --dir web dev

echo.
echo Stopping YukiNoticer-Backend...
taskkill /FI "WINDOWTITLE eq YukiNoticer-Backend*" /T /F >nul 2>&1
endlocal
