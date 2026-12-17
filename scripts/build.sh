#!/usr/bin/env bash
# Build chess-scribe release archives for the TUI and the Wails GUI on Linux,
# macOS, and Windows (amd64 and arm64).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

usage() {
  cat <<'EOF'
Usage: scripts/build.sh [options]

Build chess-scribe binaries and release archives.

Options:
  --os OS            linux, darwin, windows, or all (default: host)
  --arch ARCH        amd64, arm64, or all (default: host)
  --component C      tui, gui, or all (default: all)
  --version VER      version label for archives (default: git describe or "dev")
  --out DIR          output directory (default: dist)
  --skip-frontend    reuse the existing frontend/dist build
  --gtk3             build the Linux GUI against GTK3 + WebKit2GTK 4.1
  -h, --help         show this help

Outputs per target:
  scribe_<version>_<os>_<arch>.tar.gz|.zip          TUI binary
  scribe-gui_<version>_<os>_<arch>.tar.gz|.zip      GUI app/binary
EOF
}

host_os() {
  case "$(uname -s)" in
    Linux*) echo linux ;;
    Darwin*) echo darwin ;;
    MINGW* | MSYS* | CYGWIN*) echo windows ;;
    *) echo "unsupported host OS: $(uname -s)" >&2; exit 2 ;;
  esac
}

host_arch() {
  case "$(uname -m)" in
    x86_64 | amd64) echo amd64 ;;
    arm64 | aarch64) echo arm64 ;;
    *) echo "unsupported host architecture: $(uname -m)" >&2; exit 2 ;;
  esac
}

default_version() {
  if [ -n "${VERSION:-}" ]; then
    echo "${VERSION#v}"
    return
  fi
  if command -v git >/dev/null 2>&1 && git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    local described
    described="$(git describe --tags --always --dirty 2>/dev/null || true)"
    if [ -n "$described" ]; then
      echo "${described#v}"
      return
    fi
  fi
  echo dev
}

OS_ARG="$(host_os)"
ARCH_ARG="$(host_arch)"
COMPONENT="all"
VERSION="$(default_version)"
OUT_DIR="dist"
SKIP_FRONTEND=0
USE_GTK3=0

while [ $# -gt 0 ]; do
  case "$1" in
    --os)
      OS_ARG="${2:?--os needs a value}"
      shift 2
      ;;
    --arch)
      ARCH_ARG="${2:?--arch needs a value}"
      shift 2
      ;;
    --component)
      COMPONENT="${2:?--component needs a value}"
      shift 2
      ;;
    --version)
      VERSION="${2:?--version needs a value}"
      shift 2
      ;;
    --out)
      OUT_DIR="${2:?--out needs a value}"
      shift 2
      ;;
    --skip-frontend)
      SKIP_FRONTEND=1
      shift
      ;;
    --gtk3)
      USE_GTK3=1
      shift
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      echo "unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

VERSION="${VERSION#v}"
case "$COMPONENT" in
  tui | gui | all) ;;
  *)
    echo "invalid component: $COMPONENT (use tui, gui, or all)" >&2
    exit 2
    ;;
esac

resolve_list() {
  local value="$1" label="$2" all="$3"
  if [ "$value" = "all" ]; then
    echo "$all"
    return
  fi
  case " $all " in
    *" $value "*) echo "$value" ;;
    *)
      echo "invalid $label: $value (use $all or all)" >&2
      exit 2
      ;;
  esac
}

OS_LIST="$(resolve_list "$OS_ARG" os "linux darwin windows")"
ARCH_LIST="$(resolve_list "$ARCH_ARG" arch "amd64 arm64")"

if [ "$COMPONENT" = "all" ] || [ "$COMPONENT" = "gui" ]; then
  FRONTEND_DIR="$ROOT/cmd/gui/frontend"
  if [ "$SKIP_FRONTEND" -eq 0 ]; then
    if ! command -v npm >/dev/null 2>&1; then
      echo "npm is required to build the GUI frontend" >&2
      exit 1
    fi
    echo "==> Building Svelte frontend"
    (
      cd "$FRONTEND_DIR"
      if [ ! -d node_modules ] || [ ! -f node_modules/.package-lock.json ] || [ package-lock.json -nt node_modules/.package-lock.json ]; then
        npm ci --no-audit --no-fund
      fi
      npm run build
    )
  elif [ ! -f "$FRONTEND_DIR/dist/index.html" ]; then
    echo "--skip-frontend was set but cmd/gui/frontend/dist/index.html is missing" >&2
    exit 1
  fi
fi

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$OUT_DIR"
OUT_ABS="$(cd "$OUT_DIR" && pwd)"

make_archive() {
  local name="$1" dir="$2"
  shift 2
  if [ "$OS" = "windows" ]; then
    (cd "$dir" && zip -q -r "$OUT_ABS/${name}.zip" "$@")
    echo "  $OUT_DIR/${name}.zip"
  else
    tar -czf "$OUT_ABS/${name}.tar.gz" -C "$dir" "$@"
    echo "  $OUT_DIR/${name}.tar.gz"
  fi
}

write_info_plist() {
  local path="$1" version="$2"
  cat >"$path" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleDevelopmentRegion</key>
  <string>en</string>
  <key>CFBundleDisplayName</key>
  <string>Chess Scribe</string>
  <key>CFBundleExecutable</key>
  <string>scribe-gui</string>
  <key>CFBundleIdentifier</key>
  <string>com.nebilra.chess-scribe</string>
  <key>CFBundleInfoDictionaryVersion</key>
  <string>6.0</string>
  <key>CFBundleName</key>
  <string>Chess Scribe</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>${version}</string>
  <key>CFBundleVersion</key>
  <string>${version}</string>
  <key>LSMinimumSystemVersion</key>
  <string>12.0</string>
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
EOF
}

for OS in $OS_LIST; do
  for ARCH in $ARCH_LIST; do
    echo "==> Building $OS/$ARCH"
    STAGE="$WORK/${OS}_${ARCH}"
    mkdir -p "$STAGE"
    EXT=""
    if [ "$OS" = "windows" ]; then
      EXT=".exe"
    fi

    if [ "$COMPONENT" = "all" ] || [ "$COMPONENT" = "tui" ]; then
      echo "  TUI: cmd/tui"
      CGO_ENABLED=0 GOOS="$OS" GOARCH="$ARCH" \
        go build -trimpath -ldflags="-s -w" -o "$STAGE/scribe${EXT}" ./cmd/tui
      make_archive "scribe_${VERSION}_${OS}_${ARCH}" "$STAGE" "scribe${EXT}"
      rm -f "$STAGE/scribe${EXT}"
    fi

    if [ "$COMPONENT" = "all" ] || [ "$COMPONENT" = "gui" ]; then
      TAGS="gui,purego,production"
      if [ "$OS" = "linux" ] && [ "$USE_GTK3" -eq 1 ]; then
        TAGS="$TAGS,gtk3"
      fi
      GUI_LDFLAGS="-s -w"
      if [ "$OS" = "windows" ]; then
        GUI_LDFLAGS="$GUI_LDFLAGS -H windowsgui"
      fi
      echo "  GUI: cmd/gui (-tags $TAGS)"
      CGO_ENABLED=0 GOOS="$OS" GOARCH="$ARCH" \
        go build -trimpath -tags "$TAGS" -ldflags="$GUI_LDFLAGS" \
        -o "$STAGE/scribe-gui${EXT}" ./cmd/gui
      if [ "$OS" = "darwin" ]; then
        APP="$STAGE/scribe-gui.app"
        mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
        mv "$STAGE/scribe-gui" "$APP/Contents/MacOS/scribe-gui"
        chmod +x "$APP/Contents/MacOS/scribe-gui"
        write_info_plist "$APP/Contents/Info.plist" "$VERSION"
        make_archive "scribe-gui_${VERSION}_${OS}_${ARCH}" "$STAGE" "scribe-gui.app"
        rm -rf "$APP"
      else
        make_archive "scribe-gui_${VERSION}_${OS}_${ARCH}" "$STAGE" "scribe-gui${EXT}"
        rm -f "$STAGE/scribe-gui${EXT}"
      fi
    fi
  done
done

echo "Done. Artifacts in $OUT_DIR/"
