#!/usr/bin/env bash
# Sign the device build with the owner's certificate by calling the existing
# E:\AI\开发环境\scripts\4-sign-ipa.sh unchanged.
#
# That script signs "$HOME/clio-copy/App/build/Build/Products/<CONFIG>-iphoneos/Clio.app"
# and writes "<output>/Clio-signed-<CONFIG>.ipa". To reuse it without touching
# the old Clio's work copy, it runs with HOME pointed at a small shim home that
# holds a copy of our app at that path, and with CONFIG=ClioV2<Config> so its
# output never overwrites the old app's IPA.
#
# Usage: sign.sh [Debug|Release]
# Prints SIGNED_IPA=<windows-visible path>. The certificate is never printed.
set -euo pipefail

CONFIG="${1:-Debug}"
SIGN_SCRIPT="${SIGN_SCRIPT:-/mnt/e/AI/开发环境/scripts/4-sign-ipa.sh}"
CLIO_IOS_WORK="${CLIO_IOS_WORK:-$HOME/clio-v2}"
APP="$CLIO_IOS_WORK/app/build/Build/Products/${CONFIG}-iphoneos/Clio.app"
TAG="ClioV2${CONFIG}"
SHIM="$CLIO_IOS_WORK/sign-home"

[ -d "$APP" ] || { echo "no device build at $APP; run build first" >&2; exit 1; }
[ -f "$SIGN_SCRIPT" ] || { echo "missing $SIGN_SCRIPT" >&2; exit 1; }

mkdir -p "$SHIM/clio-copy/App/build/Build/Products/${TAG}-iphoneos"
ln -sfn "$HOME/.config" "$SHIM/.config"
ln -sfn "$HOME/.local" "$SHIM/.local"
rsync -a --delete "$APP/" "$SHIM/clio-copy/App/build/Build/Products/${TAG}-iphoneos/Clio.app/"

# The sign script prints the bundle id it chose; keep that local and quiet.
out=$(HOME="$SHIM" PATH="$HOME/.local/bin:$PATH" bash "$SIGN_SCRIPT" "$TAG" 2>&1) || {
  echo "$out" | grep -v -E "SIGNED_BUNDLE_ID|Developer|CN=" >&2
  exit 1
}
echo "$out" | grep -v -E "SIGNED_BUNDLE_ID|Developer|CN=" | grep -v "^SIGNED_IPA=" || true
ipa=$(echo "$out" | sed -n 's/^SIGNED_IPA=//p')
[ -f "$ipa" ] || { echo "signing produced no IPA" >&2; exit 1; }
echo "SIGNED_IPA=$ipa"
