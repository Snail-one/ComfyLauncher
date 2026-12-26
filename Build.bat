@echo off
setlocal
pushd "%~dp0" || exit /b 1
set "GOOS=windows"
set "GOARCH=amd64"
set "CGO_ENABLED=0"
set "COMFY_TRAY_TEST="
set "rc=1"

go version || goto finish
if /i "%~1"=="--svg" (
    magick -background none -density 288 "internal\desktop\assets\comfy-logo-single.svg" -depth 8 -compress none -define icon:auto-resize=16,20,24,28,32,36,40,44,48,56,64,96,128,256 "internal\desktop\assets\comfy.ico" || goto finish
    goto icons
)
if not exist "internal\desktop\assets\comfy.ico" (
    echo Missing comfy.ico
    goto finish
)
if not exist "internal\desktop\icon_windows_amd64.syso" goto icons
if /i not "%~1"=="--icons" goto check
:icons
echo Regenerating the Windows icon resource...
go generate ./internal/desktop || goto finish

:check
echo [1/3] Checking source...
go vet ./... || goto finish
echo [2/3] Running tests...
go test -count=1 ./... || goto finish
echo [3/3] Building ComfyLauncher.exe...
go build -trimpath -ldflags "-H windowsgui -s -w" -o "ComfyLauncher.exe" ./cmd/comfylauncher || goto finish
echo Output: "%CD%\ComfyLauncher.exe"
set "rc=0"

:finish
if not "%rc%"=="0" echo Build failed. See details above.
popd
if /i not "%~1"=="--no-pause" if /i not "%~2"=="--no-pause" pause
exit /b %rc%
