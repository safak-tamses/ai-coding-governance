#!/usr/bin/env bash
# Phase 12 release pipeline (master plan §16): cross-compile, OS-codesign the
# native binaries, checksum, and Ed25519-sign the checksum manifest.
set -euo pipefail
VERSION="${1:-0.1.0}"
OUT="dist/release/$VERSION"
mkdir -p "$OUT"
APPS="gateway-agent aigw-cli control-plane aigw-sign"

build() { # os arch
  local os="$1" arch="$2"
  for app in $APPS; do
    out="$OUT/${app}-${os}-${arch}"
    [ "$os" = "windows" ] && out="${out}.exe"
    GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go build -o "$out" "./apps/${app}"
    codesign_artifact "$os" "$out"
  done
}

codesign_artifact() { # os file
  local os="$1" f="$2"
  case "$os" in
    darwin)
      # Real OS code signing. With a Developer ID set AIGW_CODESIGN_IDENTITY;
      # otherwise ad-hoc sign (valid on disk, no notarization).
      local id="${AIGW_CODESIGN_IDENTITY:--}"
      if command -v codesign >/dev/null; then
        codesign --sign "$id" --force --options runtime "$f" && echo "codesigned (darwin): $f"
      fi ;;
    windows)
      # Authenticode via osslsigncode when a PFX is provided (CI secret).
      if [ -n "${AIGW_WIN_PFX:-}" ] && command -v osslsigncode >/dev/null; then
        osslsigncode sign -pkcs12 "$AIGW_WIN_PFX" -pass "${AIGW_WIN_PFX_PASS:-}" -in "$f" -out "$f.signed" \
          && mv "$f.signed" "$f" && echo "authenticode-signed (windows): $f"
      fi ;;
  esac
}

build darwin arm64
build darwin amd64
build linux amd64
build linux arm64
build windows amd64

( cd "$OUT" && shasum -a 256 * > SHA256SUMS )
echo "Artifacts + SHA256SUMS in $OUT"

# Sigstore keyless/ keyed signing to the public Rekor transparency log (real
# trust root, no purchased certificate) — the trust model Kubernetes et al. use.
if command -v cosign >/dev/null && [ -f cosign.key ]; then
  COSIGN_PASSWORD="${COSIGN_PASSWORD:-}" cosign sign-blob --key cosign.key --yes \
    --bundle "$OUT/SHA256SUMS.cosign.bundle" "$OUT/SHA256SUMS" \
    && echo "cosign-signed SHA256SUMS -> $OUT/SHA256SUMS.cosign.bundle (public Rekor)"
fi

# Ed25519-sign the manifest (update-channel authenticity, ADR-007).
if [ -f aigw-release.key ]; then
  go run ./apps/aigw-sign sign -key aigw-release.key -in "$OUT/SHA256SUMS"
  echo "Ed25519-signed SHA256SUMS -> $OUT/SHA256SUMS.sig"
else
  echo "Tip: 'go run ./apps/aigw-sign keygen -out aigw-release' then re-run to sign SHA256SUMS."
fi
