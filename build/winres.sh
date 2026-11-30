#!/usr/bin/env bash
# Regenerate rsrc_windows_amd64.syso (the Windows exe icon and version information) from winres/winres.json and VERSION. The generated
# .syso is tracked, so the Windows build host needs no extra tool: `go build` links it in. Run after changing the icon (winres/) or the version.
#   go install github.com/tc-hib/go-winres@latest
set -euo pipefail
. "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
command -v go-winres >/dev/null || die "go-winres is not installed (go install github.com/tc-hib/go-winres@latest)"
nums="$(printf '%s' "$VERSION" | sed 's/[^0-9.].*$//')"
IFS=. read -r a b c d <<< "$nums"
V4="${a:-0}.${b:-0}.${c:-0}.${d:-0}"
go-winres make --arch amd64 --file-version "$V4" --product-version "$V4"
ok "rsrc_windows_amd64.syso (version $V4)"
