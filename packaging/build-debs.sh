#!/usr/bin/env bash
# Builds the WeboniumOS .deb packages into ./dist-debs (or the 2nd argument).
#   packaging/build-debs.sh [version] [output-dir]
# Needs: go, node/npm, dpkg-deb.
set -euo pipefail

VERSION="${1:-0.2.0}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="${2:-$ROOT/dist-debs}"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$OUT"

echo "== building binaries and SDK ($VERSION)"
cd "$ROOT"
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64
go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$WORK/webonium-daemon" ./daemon
go build -trimpath -ldflags "-s -w" -o "$WORK/webonium" ./cli
if [ ! -f sdk/dist/webonium-sdk.js ]; then
  (cd sdk && npm install --no-audit --no-fund && npm run build)
fi

# mkdeb <name> <depends> <description> <tree>
mkdeb() {
  local name="$1" depends="$2" desc="$3" tree="$4"
  mkdir -p "$tree/DEBIAN"
  {
    echo "Package: $name"
    echo "Version: $VERSION"
    echo "Section: misc"
    echo "Priority: optional"
    echo "Architecture: amd64"
    echo "Maintainer: WeboniumOS <noreply@example.invalid>"
    [ -n "$depends" ] && echo "Depends: $depends"
    echo "Homepage: https://github.com"
    echo "Description: $desc"
  } > "$tree/DEBIAN/control"
  find "$tree" -type d -exec chmod 755 {} +
  dpkg-deb --root-owner-group -Zxz --build "$tree" "$OUT/${name}_${VERSION}_amd64.deb" >/dev/null
  echo "   $name"
}

echo "== packaging"
# webonium-daemon: the service and the command line tool
t="$WORK/daemon"; mkdir -p "$t/usr/bin"
cp -a "$ROOT/packaging/daemon/." "$t/"
install -m 755 "$WORK/webonium-daemon" "$WORK/webonium" "$t/usr/bin/"
mkdeb webonium-daemon "" "WeboniumOS system service and webonium command
 Local API, app server and the .appw installer of WeboniumOS." "$t"

# webonium-shell: launcher UI and SDK
t="$WORK/shell"; mkdir -p "$t/usr/share/webonium/shell" "$t/usr/share/webonium/sdk"
cp -a "$ROOT/shell-ui/." "$t/usr/share/webonium/shell/"
install -m 644 "$ROOT/sdk/dist/webonium-sdk.js" "$t/usr/share/webonium/sdk/"
mkdeb webonium-shell "webonium-daemon (= $VERSION)" "WeboniumOS launcher interface and SDK
 The web interface shown at login and the JavaScript SDK served to apps." "$t"

# webonium-session: how the graphical session starts
t="$WORK/session"; cp -a "$ROOT/packaging/session/." "$t/"
chmod 755 "$t/etc/xdg/labwc/autostart"   # the upload through the website drops this bit
mkdeb webonium-session "webonium-daemon (= $VERSION), webonium-shell (= $VERSION), labwc, chromium, curl, dbus-user-session, libpam-systemd" \
  "WeboniumOS graphical session
 Starts labwc and shows the WeboniumOS shell for the webonium user on tty1." "$t"

# webonium-desktop: everything a desktop needs
t="$WORK/desktop"; mkdir -p "$t"
mkdeb webonium-desktop "webonium-session (= $VERSION), network-manager, pipewire, pipewire-pulse, wireplumber, fonts-noto, fonts-noto-color-emoji, xwayland, libgl1-mesa-dri, brightnessctl, polkitd" \
  "WeboniumOS desktop (metapackage)
 Installs the WeboniumOS session, networking, sound and fonts." "$t"

echo "== done: $OUT"
ls -1 "$OUT"
