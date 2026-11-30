# KrankyBear Cut

Cross-platform Fyne app, created from the KrankyBear template.

- Names live in build/app.env; the version in VERSION (build/version.sh X.Y.Z).
- Build: build/compile-all.sh; installers via installerbear.yaml (kbinstallerbear).
- Windows software-OpenGL fallback: internal/startup/mesa_fallback*.go, assets/mesa-win.
- Keep go 1.27.x / Fyne 2.8.x; run build/tools/dep-scan.sh before releases.
