#!/bin/bash
# Run the Windows compile on the Windows build host over ssh (the source must already be there: build/sync2windows.sh).
set -euo pipefail
. "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

[ -n "${WINDOWS_HOST:-}" ] && [ -n "${WINDOWS_USER:-}" ] || die "no Windows build host: set WINDOWS_USER and WINDOWS_HOST in build/hosts.env"
WINDOWS_PATH="${WINDOWS_PATH:?set WINDOWS_PATH in build/hosts.env}"
echo "Compiling on $WINDOWS_USER@$WINDOWS_HOST ($WINDOWS_PATH)"
# `build\compile-windows.bat` changes to the project folder itself.
ssh "${SSH_OPTS[@]}" "$WINDOWS_USER@$WINDOWS_HOST" "\"${WINDOWS_PATH}\\build\\compile-windows.bat\" $*"
