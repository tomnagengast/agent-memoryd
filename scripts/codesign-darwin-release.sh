#!/usr/bin/env bash
set -euo pipefail

binary="${1:?usage: codesign-darwin-release.sh <binary> <dylib>}"
dylib="${2:?usage: codesign-darwin-release.sh <binary> <dylib>}"
identity="${MACOS_CODESIGN_IDENTITY:-}"
required="${REQUIRE_MACOS_NOTARIZATION:-false}"

if [ -z "${identity}" ]; then
  if [ "${required}" = "true" ]; then
    echo "MACOS_CODESIGN_IDENTITY is required for notarized releases" >&2
    exit 1
  fi
  echo "MACOS_CODESIGN_IDENTITY is not set; skipping macOS code signing"
  exit 0
fi

if ! command -v codesign >/dev/null 2>&1; then
  echo "codesign is required for macOS release signing" >&2
  exit 1
fi

for artifact in "${dylib}" "${binary}"; do
  if [ ! -f "${artifact}" ]; then
    echo "artifact not found: ${artifact}" >&2
    exit 1
  fi

  codesign \
    --force \
    --timestamp \
    --options runtime \
    --sign "${identity}" \
    "${artifact}"

  codesign --verify --strict --verbose=2 "${artifact}"
done
