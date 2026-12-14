#!/bin/sh
# Installs textbridge into ~/.local/bin. Builds from source when Go is
# available, otherwise downloads the latest release binary.
set -e
REPO="${TEXTBRIDGE_REPO:-ksimonelli/textbridge}"
BIN_DIR="$HOME/.local/bin"
mkdir -p "$BIN_DIR"
ROOT="$(cd "$(dirname "$0")/.." 2>/dev/null && pwd)"

if command -v go >/dev/null 2>&1 && [ -f "$ROOT/go.mod" ]; then
	echo "Building from source with $(go version)"
	(cd "$ROOT" && go build -trimpath -o "$BIN_DIR/textbridge" ./cmd/textbridge)
else
	case "$(uname -o 2>/dev/null || uname -s)" in
	Android) asset=textbridge-android-arm64 ;;
	Darwin) asset=textbridge-macos-arm64 ;;
	*) asset=textbridge-linux-amd64 ;;
	esac
	url="https://github.com/$REPO/releases/latest/download/$asset"
	echo "Downloading $url"
	curl -fL -o "$BIN_DIR/textbridge" "$url"
fi
chmod +x "$BIN_DIR/textbridge"

case ":$PATH:" in
*":$BIN_DIR:"*) ;;
*) echo "Note: add $BIN_DIR to PATH (for example in ~/.bashrc)." ;;
esac

if [ "$(uname -o 2>/dev/null)" = "Android" ]; then
	command -v adb >/dev/null 2>&1 || echo "Next: pkg install android-tools  (needed for linking)"
fi
echo "Installed: $BIN_DIR/textbridge ($("$BIN_DIR/textbridge" version))"
