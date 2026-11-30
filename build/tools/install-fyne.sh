#!/bin/bash

# Install Fyne for Linux systems, pinned to whatever go.mod already specifies — do not
# `go get @latest` here. An unpinned fetch can bump Fyne to a version that pulls in a newer
# go-gl/glfw pre-release with a new Wayland backend build requirement (needs libwayland >=
# 1.20), silently breaking builds on older Ubuntu/Debian boxes. To bump Fyne intentionally,
# use ./update-deps.sh or run `go get fyne.io/fyne/v2@<version>` explicitly, then test the
# Linux build before relying on it.
go mod download
go mod tidy
