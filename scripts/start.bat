@echo off
setlocal
chcp 65001 >nul
cd /d "%~dp0.."

if not exist "configs\config.yaml" (
    if exist "configs\config.example.yaml" (
        copy /Y "configs\config.example.yaml" "configs\config.yaml" >nul
        echo [YukiNoticer] Created configs\config.yaml from configs\config.example.yaml
    ) else (
        echo [YukiNoticer] configs\config.yaml will be auto-generated on startup.
    )
)

if not exist "web\dist\index.html" (
    echo [YukiNoticer] WebUI bundle not found, building web\dist once...
    call pnpm --dir web run build
    if errorlevel 1 (
        echo [YukiNoticer] WebUI build failed.
        pause
        exit /b 1
    )
)

echo.
echo Starting YukiNoticer (Integrated WebUI + API)...
echo   Config File : configs\config.yaml
echo.

go run ./cmd/yukinoticer %*
endlocal
