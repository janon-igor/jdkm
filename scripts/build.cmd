@echo off
rem Compila o jdkm no Windows. Precisa do Go instalado (https://go.dev/dl/).
rem Uso: scripts\build.cmd [versão]
setlocal
set VERSION=%1
if "%VERSION%"=="" set VERSION=0.1.0
cd /d "%~dp0.."
if not exist dist mkdir dist
set CGO_ENABLED=0
set GOOS=windows
set GOARCH=amd64
go build -trimpath -ldflags "-s -w -X jdkm/internal/app.Version=%VERSION%" -o dist\jdkm.exe .\cmd\jdkm || exit /b 1
go build -trimpath -ldflags "-s -w" -o dist\jdkm-poc.exe .\cmd\jdkm-poc || exit /b 1
echo Pronto: dist\jdkm.exe e dist\jdkm-poc.exe
