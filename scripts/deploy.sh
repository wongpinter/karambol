#!/usr/bin/env bash
# Builds the PixiJS client and Go server, installs the binary, and restarts the
# production systemd unit. Run on the wongpinter.com host for karambol.wongpinter.com.
#
# Overrides:
#   KARAMBOL_BIN_DIR    install directory for the binary (default: ~/.local/bin)
#   KARAMBOL_HEALTH_URL health check URL after restart (default: http://127.0.0.1:3105/api/health)
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN_DIR="${KARAMBOL_BIN_DIR:-$HOME/.local/bin}"
HEALTH_URL="${KARAMBOL_HEALTH_URL:-http://127.0.0.1:3105/api/health}"

cd "$ROOT"

echo "==> building client"
(cd client && npm run build)

echo "==> building server"
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$ROOT/bin/karambol-server" ./cmd/server

install -d "$BIN_DIR"
install -m 0755 "$ROOT/bin/karambol-server" "$BIN_DIR/karambol-server"

echo "==> restarting karambol.service"
sudo systemctl restart karambol

for _ in $(seq 1 20); do
  if curl -fsS "$HEALTH_URL" >/dev/null 2>&1; then
    echo "healthy: $HEALTH_URL"
    exit 0
  fi
  sleep 0.5
done

echo "health check failed: $HEALTH_URL" >&2
sudo systemctl status karambol --no-pager >&2 || true
exit 1
