#!/usr/bin/env bash
# Builds dist/QC-Lab-Setup.exe (32-bit x86: runs on 32- and 64-bit Windows 10/11).
# Needs: Go 1.21+, llvm-rc, llvm-cvtres. No network access needed.
set -euo pipefail
cd "$(dirname "$0")"
export GOOS=windows GOARCH=386 CGO_ENABLED=0
LDFLAGS="-s -w -H windowsgui -buildid="

build_res() { # $1 = launcher|setup
  llvm-rc /nologo /fo "res/$1.res" "res/$1.rc"
  llvm-cvtres /nologo /machine:x86 /out:"$1/rsrc_windows_386.syso" "res/$1.res"
  rm -f "res/$1.res"
}

build_res launcher
build_res setup

mkdir -p setup/payload dist
cp ../QC-Lab.html setup/payload/QC-Lab.html
go build -trimpath -ldflags "$LDFLAGS" -o setup/payload/QC-Lab.exe ./launcher
go vet ./...
go build -trimpath -ldflags "$LDFLAGS" -o dist/QC-Lab-Setup.exe ./setup
ls -l dist/QC-Lab-Setup.exe
