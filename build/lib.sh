# Shared by the build scripts: source this, do not run it.
#   . "$(dirname "${BASH_SOURCE[0]}")/lib.sh"            (from build/)
#   . "$(dirname "${BASH_SOURCE[0]}")/../lib.sh"         (from build/tools/)
# Moves to the project root (the folder holding go.mod), then loads, in this order:
#   build/app.env    the project's names (KB_*)
#   VERSION          the version (VERSION)
#   build/hosts.env  optional, git-ignored: the build hosts (see hosts.env.sample); HOSTS_ENV=file uses another one

_lib_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$_lib_dir"
while [ ! -f "$ROOT/go.mod" ] && [ "$ROOT" != "/" ]; do ROOT="$(dirname "$ROOT")"; done
[ -f "$ROOT/go.mod" ] || { echo "lib.sh: no go.mod above $_lib_dir" >&2; return 1 2>/dev/null || exit 1; }
cd "$ROOT" || exit 1
PROJECT_DIR="$(basename "$ROOT")"   # also the folder name used on the build hosts

# shellcheck disable=SC1091
[ -f build/app.env ] && . build/app.env
VERSION="$(tr -d '[:space:]' < VERSION 2>/dev/null)"
[ -n "$VERSION" ] || echo "lib.sh: VERSION is missing or empty" >&2
# shellcheck disable=SC1090
HOSTS_FILE="${HOSTS_ENV:-build/hosts.env}"
[ -f "$HOSTS_FILE" ] && . "$HOSTS_FILE"

# makensis (run by kbinstallerbear for the winexe target) aborts with std::bad_alloc under the C/unset
# locale, e.g. when started from an IDE; a UTF-8 locale avoids it.
case "${LC_ALL:-${LANG:-C}}" in C|POSIX) export LC_ALL=en_US.UTF-8 ;; esac

GREEN=$'\033[0;32m'; BLUE=$'\033[0;34m'; YELLOW=$'\033[1;33m'; RED=$'\033[0;31m'; NC=$'\033[0m'
section() { printf '\n%s=== %s ===%s\n' "$BLUE" "$*" "$NC"; }
ok()      { printf '%s✓ %s%s\n' "$GREEN" "$*" "$NC"; }
warn()    { printf '%s⚠ %s%s\n' "$YELLOW" "$*" "$NC" >&2; }
die()     { printf '%s✗ %s%s\n' "$RED" "$*" "$NC" >&2; exit 1; }

SSH_OPTS=(-o BatchMode=yes -o StrictHostKeyChecking=accept-new -o ConnectTimeout=10)
[ -n "${SSH_KEY:-}" ] && SSH_OPTS+=(-i "${SSH_KEY/#\~/$HOME}")

# What a remote build does not need, anchored at the project root: other platforms' outputs, test material, lab scripts (hosts, keys),
# the retired legacy scripts, and the Windows Mesa DLLs. Used by the sync scripts (rsync and tar forms).
SYNC_ROOT_EXCLUDES=(.git bin installers test test-output scripts mesa-staging .claude)
SYNC_FILE_EXCLUDES=(build/hosts.env build/legacy 'assets/mesa-win/*.dll')
SYNC_ANY_EXCLUDES=(.DS_Store '*.swp')
rsync_excludes() {
    local n
    for n in "${SYNC_ROOT_EXCLUDES[@]}" "${SYNC_FILE_EXCLUDES[@]}"; do printf '%s\n' "--exclude=/$n"; done
    for n in "${SYNC_ANY_EXCLUDES[@]}"; do printf '%s\n' "--exclude=$n"; done
}
tar_excludes() {
    local n
    for n in "${SYNC_ROOT_EXCLUDES[@]}" "${SYNC_FILE_EXCLUDES[@]}"; do printf '%s\n' "--exclude=./$n"; done
    for n in "${SYNC_ANY_EXCLUDES[@]}"; do printf '%s\n' "--exclude=$n"; done
}
