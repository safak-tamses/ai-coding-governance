#!/usr/bin/env bash
# Simple installer: copies release binaries to /usr/local/bin and installs the
# systemd unit. Run as root. (master plan §12)
set -euo pipefail
VERSION="${1:-0.1.0}"; REL="dist/release/$VERSION"
install -m0755 "$REL/gateway-agent-linux-amd64" /usr/local/bin/gateway-agent
install -m0755 "$REL/aigw-cli-linux-amd64"      /usr/local/bin/aigw
install -m0755 "$REL/control-plane-linux-amd64" /usr/local/bin/control-plane
install -m0644 deployment/linux/aigw-gateway.service /lib/systemd/system/aigw-gateway.service
systemctl daemon-reload || true
echo "AIGW installed. Enable with: systemctl enable --now aigw-gateway"
