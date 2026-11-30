#!/bin/bash
# Copy the source to the Linux build host, compile the GUI there and fetch the binaries.
# Host details come from build/hosts.env (UBUNTU_USER, UBUNTU_HOST, UBUNTU_PATH); see build/hosts.env.sample.
set -euo pipefail
. "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

[ -n "${UBUNTU_HOST:-}" ] && [ -n "${UBUNTU_USER:-}" ] || die "no Linux build host: set UBUNTU_USER and UBUNTU_HOST in build/hosts.env"
UBUNTU_PATH="${UBUNTU_PATH:-/home/$UBUNTU_USER/TaniumClientMigrator}"
TARGET="$UBUNTU_USER@$UBUNTU_HOST"
SSH=(ssh "${SSH_OPTS[@]}")
remote() { "${SSH[@]}" "$TARGET" "set -euo pipefail; source ~/.bash_profile >/dev/null 2>&1 || true; source ~/.profile >/dev/null 2>&1 || true; export PATH=\$PATH:/usr/local/go/bin; cd '$UBUNTU_PATH'; $1"; }

section "Syncing to $TARGET:$UBUNTU_PATH"
"${SSH[@]}" "$TARGET" "mkdir -p '$UBUNTU_PATH'"
# Only what a Linux build needs (see SYNC_*_EXCLUDES in lib.sh).
EXCL=(); while IFS= read -r l; do EXCL+=("$l"); done < <(rsync_excludes)   # bash 3.2 has no mapfile
rsync -a --delete "${EXCL[@]}" -e "ssh ${SSH_OPTS[*]}" ./ "$TARGET:$UBUNTU_PATH/"
ok "synced"

section "Compiling on $UBUNTU_HOST"
remote "./build/compile-linux.sh ${1:-}"

section "Fetching binaries"
mkdir -p "bin"
rm -f "bin/${KB_FPM_NAME}"-linux-*
scp -q "${SSH_OPTS[@]}" "$TARGET:$UBUNTU_PATH/bin/${KB_FPM_NAME}-linux-*" "bin/" || die "could not fetch the Linux binaries"
ls -lh "bin/${KB_FPM_NAME}"-linux-*

# Prerequisites on the build host (Ubuntu/Debian): Go (https://go.dev/dl/), then
#   sudo apt-get install -y build-essential pkg-config libgl1-mesa-dev libx11-dev libxcursor-dev libxrandr-dev \
#        libxinerama-dev libxi-dev libxxf86vm-dev gcc-aarch64-linux-gnu
# and for the arm64 build: sudo dpkg --add-architecture arm64 && sudo apt-get update, then the same -dev packages with :arm64.
