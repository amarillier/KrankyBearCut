#!/usr/bin/env bash
# Build the dev binary for this machine and run it (names come from build/app.env).
. "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
rm -f debug.log
go build -o "$KB_DEV_BINARY" . || exit 1
build/tools/setIcon.sh "$KB_MAC_ICON" "./$KB_DEV_BINARY"
clear
"./$KB_DEV_BINARY" "$@"   # -x  > debug.log 2>&1
