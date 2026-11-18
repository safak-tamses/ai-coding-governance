#!/usr/bin/env bash
# Builds a signed macOS installer package (master plan §12, §16). Uses the
# release binaries in dist/release/<version>. With AIGW_CODESIGN_IDENTITY /
# AIGW_PKG_IDENTITY set, the binaries and package are Developer-ID signed;
# otherwise an unsigned/ad-hoc package is produced.
set -euo pipefail
VERSION="${1:-0.1.0}"
ARCH="${2:-arm64}"
REL="dist/release/$VERSION"
ROOT="dist/pkgroot-$ARCH"
rm -rf "$ROOT"; mkdir -p "$ROOT/usr/local/bin"
for app in gateway-agent aigw-cli control-plane aigw-sign; do
  name="$app"; [ "$app" = "aigw-cli" ] && name="aigw"
  cp "$REL/${app}-darwin-${ARCH}" "$ROOT/usr/local/bin/$name"
  chmod +x "$ROOT/usr/local/bin/$name"
done
OUT="$REL/aigw-${VERSION}-${ARCH}.pkg"
pkgbuild --root "$ROOT" \
  --identifier io.aigateway.aigw \
  --version "$VERSION" \
  --install-location / \
  ${AIGW_PKG_IDENTITY:+--sign "$AIGW_PKG_IDENTITY"} \
  "$OUT"
echo "built $OUT"
