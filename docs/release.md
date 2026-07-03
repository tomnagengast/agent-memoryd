# Release

Releases are tag driven. A pushed semver tag builds `memoryd` with GoReleaser on macOS arm64, signs `memoryd` and the bundled zvec native library, notarizes the release archive, creates a GitHub release, uploads checksummed archives, and publishes the `memoryd-cli` Homebrew cask to `tomnagengast/homebrew-tap`.

## Release Setup

The Homebrew tap lives at `tomnagengast/homebrew-tap`. Keep `HOMEBREW_TAP_GITHUB_TOKEN` set in the `tomnagengast/agent-memoryd` repository secrets. The token needs contents write access to that tap repository.

The release workflow uses the repository `GITHUB_TOKEN` for the GitHub release itself.

macOS releases require Apple Developer ID signing and App Store Connect notarization secrets:

```text
MACOS_CODESIGN_CERTIFICATE
MACOS_CODESIGN_CERTIFICATE_PASSWORD
MACOS_CODESIGN_IDENTITY
MACOS_NOTARY_KEY
MACOS_NOTARY_KEY_ID
MACOS_NOTARY_ISSUER_ID
```

`MACOS_CODESIGN_CERTIFICATE` is the base64-encoded `.p12` export for a Developer ID Application certificate. `MACOS_CODESIGN_IDENTITY` is the exact `codesign` identity name, for example `Developer ID Application: Example Name (TEAMID)`. `MACOS_NOTARY_KEY` is the base64-encoded App Store Connect API key `.p8`; the key id and issuer id come from App Store Connect.

## Local Checks

Download native libraries and run the standard checks:

```sh
mise run zvec-libs
mise run fmt
mise run test
mise run build
./memoryd --version
```

Verify release packaging without publishing:

```sh
goreleaser check
PWD="$(pwd)" goreleaser release --snapshot --clean
```

The GoReleaser build uses cgo, downloads the macOS arm64 zvec library, bundles `libzvec_c_api.dylib`, and runs `scripts/clean-darwin-rpaths.sh` so the release binary loads the dylib from the archive or cask staging directory.

Snapshot releases skip signing and notarization when the Apple secrets are not present. Tagged releases set `REQUIRE_MACOS_NOTARIZATION=true`, so missing signing or notary secrets fail the release instead of publishing an unnotarized artifact.

## Local Release

A release can also be cut from a Mac that has the Developer ID identity in its login keychain and a stored `notarytool` keychain profile (`xcrun notarytool store-credentials <name> --apple-id ... --team-id ... --password <app-specific-password>`). This avoids exporting the certificate or provisioning App Store Connect API key secrets:

```sh
GITHUB_TOKEN="$(gh auth token)" \
HOMEBREW_TAP_GITHUB_TOKEN="$(gh auth token)" \
MACOS_CODESIGN_IDENTITY="Developer ID Application: Your Name (TEAMID)" \
MACOS_NOTARY_KEYCHAIN_PROFILE="<profile-name>" \
REQUIRE_MACOS_NOTARIZATION=true \
goreleaser release --clean
```

`MACOS_NOTARY_KEYCHAIN_PROFILE` makes `scripts/notarize-darwin-archive.sh` submit with `--keychain-profile` instead of the `MACOS_NOTARY_KEY`/`MACOS_NOTARY_KEY_ID`/`MACOS_NOTARY_ISSUER_ID` trio used in CI. Set `MACOS_NOTARY_KEYCHAIN` to a keychain path when the profile lives outside the login keychain (for example a temporary keychain created for an unattended release).

## Cut A Release

Update `CHANGELOG.md`, merge the release commit to `main`, then create and push the next semver tag:

```sh
git tag -a v0.1.1 -m "v0.1.1"
git push origin v0.1.1
```

The `release` workflow only publishes from tag refs matching `v*.*.*`.

## Post-Publish Verification

Install from Homebrew and verify the cask caveat path:

```sh
brew tap tomnagengast/tap
brew install --cask tomnagengast/tap/memoryd-cli
memoryd --version
memoryd init --fresh
memoryd status
```

If GitHub release publishing succeeds but the tap update fails, fix forward by rerunning the release workflow after correcting the tap token or by manually updating the generated cask with the published artifact URLs and checksums.
