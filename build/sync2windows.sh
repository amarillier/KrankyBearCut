#!/bin/bash
# Copy the source to the Windows build host, or fetch the built exe back.
#   build/sync2windows.sh              copy the source to Windows
#   build/sync2windows.sh sync-back    fetch bin/<KB_WINDOWS_EXE> from Windows into this project
# Uses the SMB share named in build/hosts.env when set (fast rsync), otherwise copies over ssh.
set -euo pipefail
. "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

case "${1:-}" in
    -h|--help|-\?) sed -n '2,6p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; exit 0 ;;
esac
MODE="${1:-sync}"
[ -n "${WINDOWS_HOST:-}" ] && [ -n "${WINDOWS_USER:-}" ] || die "no Windows build host: set WINDOWS_USER and WINDOWS_HOST in build/hosts.env"
WINDOWS_PATH="${WINDOWS_PATH:?set WINDOWS_PATH in build/hosts.env}"
TARGET="$WINDOWS_USER@$WINDOWS_HOST"

# The share, if configured and reachable (mounted here, or mountable).
SHARE=""
if [ -n "${WINDOWS_SHARE_MOUNT:-}" ] && [ -n "${WINDOWS_SHARE_PATH:-}" ]; then
    if ! mount | grep -q " on ${WINDOWS_SHARE_MOUNT} "; then
        if [ -n "${WINDOWS_SHARE_SMB:-}" ]; then
            echo "Mounting $WINDOWS_SHARE_SMB on $WINDOWS_SHARE_MOUNT"
            mkdir -p "$WINDOWS_SHARE_MOUNT"
            mount -t smbfs "$WINDOWS_SHARE_SMB" "$WINDOWS_SHARE_MOUNT" 2>/dev/null || warn "could not mount the share: using ssh instead"
        fi
    fi
    mount | grep -q " on ${WINDOWS_SHARE_MOUNT} " && SHARE="$WINDOWS_SHARE_MOUNT/$WINDOWS_SHARE_PATH"
fi

# (bash 3.2 on macOS has no mapfile)
RSYNC_EXCL=(); while IFS= read -r l; do RSYNC_EXCL+=("$l"); done < <(rsync_excludes)
TAR_EXCL=();   while IFS= read -r l; do TAR_EXCL+=("$l"); done < <(tar_excludes)

if [ "$MODE" = "sync-back" ]; then
    section "Fetching the Windows build"
    mkdir -p "bin"
    rm -f "bin/${KB_WINDOWS_EXE}"
    if [ -n "$SHARE" ]; then
        rsync -rtv --modify-window=2 --include="${KB_WINDOWS_EXE}" --exclude='*' "$SHARE/bin/" "bin/"
    else
        scp -q "${SSH_OPTS[@]}" "$TARGET:${WINDOWS_PATH//\\//}/bin/${KB_WINDOWS_EXE}" "bin/"
    fi
    ls -lh "bin/${KB_WINDOWS_EXE}"
    exit 0
fi

if [ -n "$SHARE" ]; then section "Syncing to Windows through the share $SHARE"; else section "Syncing to Windows over ssh ($TARGET:$WINDOWS_PATH)"; fi
if [ -n "$SHARE" ]; then
    mkdir -p "$SHARE"
    # -rt, not -a: owners and permissions mean nothing on an SMB share. No --delete: leave Windows-built files alone.
    rsync -rtv --modify-window=2 "${RSYNC_EXCL[@]}" ./ "$SHARE/" | tail -n 5
else
    ssh "${SSH_OPTS[@]}" "$TARGET" "if not exist \"$WINDOWS_PATH\" mkdir \"$WINDOWS_PATH\"" >/dev/null
    COPYFILE_DISABLE=1 tar "${TAR_EXCL[@]}" -czf - . \
        | ssh "${SSH_OPTS[@]}" "$TARGET" "tar -xzf - -C \"$WINDOWS_PATH\""
fi
ok "synced"
