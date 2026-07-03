#!/usr/bin/env bash
set -euo pipefail

archive="${1:?usage: notarize-darwin-archive.sh <archive> <marker>}"
marker="${2:?usage: notarize-darwin-archive.sh <archive> <marker>}"
required="${REQUIRE_MACOS_NOTARIZATION:-false}"

key="${MACOS_NOTARY_KEY:-}"
key_id="${MACOS_NOTARY_KEY_ID:-}"
issuer_id="${MACOS_NOTARY_ISSUER_ID:-}"
keychain_profile="${MACOS_NOTARY_KEYCHAIN_PROFILE:-}"

if [ -z "${key}" ] && [ -z "${key_id}" ] && [ -z "${issuer_id}" ] && [ -z "${keychain_profile}" ]; then
  if [ "${required}" = "true" ]; then
    echo "MACOS_NOTARY_KEYCHAIN_PROFILE, or MACOS_NOTARY_KEY, MACOS_NOTARY_KEY_ID, and MACOS_NOTARY_ISSUER_ID, are required for notarized releases" >&2
    exit 1
  fi
  echo "macOS notary credentials are not set; skipping notarization for ${archive}"
  printf "notarization skipped\n" >"${marker}"
  exit 0
fi

if [ -z "${keychain_profile}" ]; then
  missing=0
  for name in MACOS_NOTARY_KEY MACOS_NOTARY_KEY_ID MACOS_NOTARY_ISSUER_ID; do
    if [ -z "${!name:-}" ]; then
      echo "${name} is required when notarization is configured" >&2
      missing=1
    fi
  done
  if [ "${missing}" -ne 0 ]; then
    exit 1
  fi
fi

if ! command -v xcrun >/dev/null 2>&1; then
  echo "xcrun is required for macOS notarization" >&2
  exit 1
fi

case "${archive}" in
  *.zip) ;;
  *)
    echo "Apple notarization requires a zip, dmg, or pkg archive; got ${archive}" >&2
    exit 1
    ;;
esac

if [ -n "${keychain_profile}" ]; then
  keychain_args=()
  if [ -n "${MACOS_NOTARY_KEYCHAIN:-}" ]; then
    keychain_args=(--keychain "${MACOS_NOTARY_KEYCHAIN}")
  fi
  xcrun notarytool submit "${archive}" \
    --keychain-profile "${keychain_profile}" \
    ${keychain_args[@]+"${keychain_args[@]}"} \
    --wait \
    --timeout 20m

  printf "notarized\n" >"${marker}"
  exit 0
fi

tmpdir="$(mktemp -d)"
trap 'rm -rf "${tmpdir}"' EXIT
key_path="${tmpdir}/AuthKey.p8"

base64_decode() {
  if base64 --help 2>&1 | grep -q -- "--decode"; then
    base64 --decode
  else
    base64 -D
  fi
}

if [ -f "${key}" ]; then
  cp "${key}" "${key_path}"
elif printf "%s" "${key}" | grep -q "BEGIN PRIVATE KEY"; then
  printf "%s" "${key}" >"${key_path}"
else
  printf "%s" "${key}" | base64_decode >"${key_path}"
fi

xcrun notarytool submit "${archive}" \
  --key "${key_path}" \
  --key-id "${key_id}" \
  --issuer "${issuer_id}" \
  --wait \
  --timeout 20m

printf "notarized\n" >"${marker}"
