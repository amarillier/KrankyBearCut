#!/bin/bash
# Build everything for this app: checks, the app on macOS (here), Linux and Windows (their build hosts), the Windows Mesa fallback bundle,
# and the installers (deb, rpm, macpkg, Windows exe and msi) with InstallerBear. Output: bin/ (binaries, mesa-fallback) and installers/.
#
#   build/compile-all.sh [options]
#     --skip-tests          do not run go vet / go test first
#     --skip-mac            skip the macOS build
#     --skip-linux          skip the Linux build (build host)
#     --skip-windows        skip the Windows build (build host)
#     --skip-mesa-check     do not look for a newer Mesa3D release
#     --ignore-mesa-update  carry on even if a newer Mesa3D release exists
#     --no-package          build the binaries only: no installers
#   Build hosts: build/hosts.env (see build/hosts.env.sample). Names: build/app.env. Version: the VERSION file.
set -euo pipefail
. "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

TESTS=1; MAC=1; LINUX=1; WINDOWS=1; MESA_CHECK=1; IGNORE_MESA=0; PACKAGE=1
for a in "$@"; do
    case "$a" in
        --skip-tests) TESTS=0 ;;
        --skip-mac) MAC=0 ;;
        --skip-linux) LINUX=0 ;;
        --skip-windows) WINDOWS=0 ;;
        --skip-mesa-check) MESA_CHECK=0 ;;
        --ignore-mesa-update) IGNORE_MESA=1 ;;
        --no-package) PACKAGE=0 ;;
        -h|--help) sed -n '2,13p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; exit 0 ;;
        *) die "unknown option $a (try --help)" ;;
    esac
done
START=$SECONDS
echo "$KB_PROJECT_TITLE - build everything ($VERSION)"
mkdir -p bin installers

# ---- checks --------------------------------------------------------------------------------------------------------------
section "Version"
build/version.sh check

section "Dependency vulnerability scan"
build/tools/dep-scan.sh || warn "dependency scan reported problems or could not run (see above)"

if [ $MESA_CHECK -eq 1 ] && [ $WINDOWS -eq 1 ] && [ -f assets/mesa-win/MESA_VERSION ]; then
    section "Mesa3D update check"
    set +e; build/tools/check_mesa_updates.sh; st=$?; set -e
    case $st in
        0) ;;
        2) if [ $IGNORE_MESA -eq 1 ]; then warn "a newer Mesa3D is available, continuing (--ignore-mesa-update)"
           else echo "Stopping so a newer Mesa3D can be fetched (build/tools/get-mesa.sh --install)."; echo "Use --ignore-mesa-update to carry on, or --skip-mesa-check to skip this check."; exit 1; fi ;;
        *) warn "Mesa3D update check failed (exit $st): continuing" ;;
    esac
fi

if [ $TESTS -eq 1 ]; then
    section "go vet and go test"
    go vet ./... 2>&1 | grep -v "^#\|ld: warning" || true
    go test ./... 2>&1 | grep -v "no test files\|^#\|ld: warning"
fi

# ---- builds --------------------------------------------------------------------------------------------------------------
# Remove the old binaries of every platform first, so a platform that fails or is skipped never leaves a stale one behind.
rm -f "bin/${KB_FPM_NAME}"-* "bin/${KB_WINDOWS_EXE}"
if [ $MAC -eq 1 ]; then section "macOS"; build/compile-mac.sh; fi
if [ $LINUX -eq 1 ]; then section "Linux"; build/sync2ubuntubuild.sh; fi
if [ $WINDOWS -eq 1 ]; then
    section "Windows"
    build/winres.sh || warn "could not regenerate the Windows icon resource: using the committed one"
    build/sync2windows.sh
    build/compile-windows-ssh.sh
    build/sync2windows.sh sync-back
fi

# ---- Windows software OpenGL fallback bundle (portable users: ship beside the exe) --------------------------------------
if [ $WINDOWS -eq 1 ]; then
    section "Mesa3D fallback bundle"
    if [ -f assets/mesa-win/opengl32.dll ] && [ -f assets/mesa-win/libgallium_wgl.dll ]; then
        rm -rf bin/mesa-fallback bin/mesa-fallback.zip
        mkdir -p bin/mesa-fallback
        cp assets/mesa-win/opengl32.dll assets/mesa-win/libgallium_wgl.dll assets/mesa-win/MESA_VERSION assets/mesa-win/.force-mesa-*.sample bin/mesa-fallback/
        # the attribution ships with the DLLs (build/tools/fetch_mesa_licenses.sh)
        cp assets/mesa-win/MESA-NOTICE.txt assets/mesa-win/MESA-LICENSE.rst bin/mesa-fallback/ 2>/dev/null || warn "MESA-NOTICE.txt missing: run build/tools/fetch_mesa_licenses.sh"
        [ -d assets/mesa-win/licenses ] && cp -R assets/mesa-win/licenses bin/mesa-fallback/licenses
        (cd bin && zip -qr mesa-fallback.zip mesa-fallback)
        ok "bin/mesa-fallback ($(cat assets/mesa-win/MESA_VERSION)) and mesa-fallback.zip"
    else
        warn "assets/mesa-win/*.dll missing: run build/tools/get-mesa.sh --install; the Windows package will have no software-OpenGL fallback"
    fi
fi

# ---- installers ----------------------------------------------------------------------------------------------------------
if [ $PACKAGE -eq 1 ]; then
    section "Installers (InstallerBear)"
    KBIB="$(command -v kbinstallerbear || true)"; [ -n "$KBIB" ] || KBIB="$HOME/bin/kbinstallerbear"
    [ -x "$KBIB" ] || die "kbinstallerbear not found: put it on PATH or in ~/bin (or use --no-package)"
    rm -f installers/*
    "$KBIB" build -p installerbear.yaml --set version="$VERSION"
fi

section "Done in $((SECONDS - START))s ($VERSION)"
ls -lh bin 2>/dev/null || true
ls -lh installers 2>/dev/null || true

echo "'Copy installer to Windows for testing"
rm ~/AllanMWin/Allan/Source/go/KrankyBearCut/installers/*
cp installers/*.exe ~/AllanMWin/Allan/Source/go/KrankyBearCut/installers