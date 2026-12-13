#!/usr/bin/env bash
# Build the Clio iPhone app inside the clio-ios-nvme WSL distro with the Linux
# xcodebuild and the Xcode Darwin SDK already installed there.
#
# Usage: build-app.sh --src <ios dir, WSL path> [--mode build|test-build|check] [--config Debug|Release]
#   build       device build (iphoneos) + unsigned IPA in $CLIO_IOS_WORK/out
#   test-build  simulator build-for-testing of the app and ClioTests
#   check       xcodegen only (fast project validation)
#
# The source is copied read-only into $CLIO_IOS_WORK/app; the repo is never touched.
set -euo pipefail

[ -f "$HOME/.config/sweetpad/linux-env.sh" ] && source "$HOME/.config/sweetpad/linux-env.sh"
export OAD_DIR="${OAD_DIR:-$HOME/opt/omarchy-apple-dev}"
export PATH="$HOME/.local/bin:$OAD_DIR/linux-bin:$PATH"

SRC=""
MODE="build"
CONFIG="Debug"
while [ $# -gt 0 ]; do
  case "$1" in
    --src) SRC="$2"; shift 2 ;;
    --mode) MODE="$2"; shift 2 ;;
    --config) CONFIG="$2"; shift 2 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done
[ -n "$SRC" ] && [ -f "$SRC/project.yml" ] || { echo "--src must point at the ios/ directory" >&2; exit 2; }

CLIO_IOS_WORK="${CLIO_IOS_WORK:-$HOME/clio-v2}"
WORK="$CLIO_IOS_WORK/app"
OUT="$CLIO_IOS_WORK/out"
here="$(cd "$(dirname "$0")" && pwd)"
t_all=$(date +%s)

# Share the old pipeline's lock so parallel sessions never build at once.
exec 9>/tmp/clio-local-build.lock
if ! flock -n 9; then
  echo "==> another local build is running, waiting..."
  flock 9
fi

echo "==> [1/4] copy sources to $WORK"
mkdir -p "$WORK" "$OUT"
rsync -a --delete \
  --exclude '.build' --exclude 'build' --exclude 'Vendor' --exclude '*.xcodeproj' \
  --exclude 'shots' --exclude 'scripts/local.ps1' \
  "$SRC/" "$WORK/"

if [ "$MODE" != "check" ]; then
  echo "==> [2/4] libtailscale"
  if [ -n "${LIBTAILSCALE_SCRIPT:-}" ]; then lt="$LIBTAILSCALE_SCRIPT"; else lt="$here/build-libtailscale.sh"; fi
  bash "$lt"
  commit="${LIBTAILSCALE_COMMIT:-6e39932dde8ba75d13a79281cb0792d78e74e79f}"
  mkdir -p "$WORK/Vendor/libtailscale"
  cp "$CLIO_IOS_WORK/cache/libtailscale/$commit/libtailscale_ios.a" "$WORK/Vendor/libtailscale/"
fi

echo "==> [3/4] xcodegen"
(cd "$WORK" && xcodegen generate --spec project.yml --quiet)
if [ "$MODE" = "check" ]; then
  echo "==> check passed in $(( $(date +%s) - t_all ))s"
  exit 0
fi

common=(
  -project "$WORK/Clio.xcodeproj"
  -scheme Clio
  -skipPackagePluginValidation
  -skipMacroValidation
  CODE_SIGNING_ALLOWED=NO
  CODE_SIGNING_REQUIRED=NO
  CODE_SIGN_IDENTITY=""
  SWIFT_ENABLE_EXPLICIT_MODULES=NO
  SWIFT_PRECOMPILE_BRIDGING_HEADER=NO
)

if [ "$MODE" = "test-build" ]; then
  echo "==> [4/4] xcodebuild build-for-testing (iphonesimulator)"
  t0=$(date +%s)
  set +e
  "$OAD_DIR/linux-bin/xcodebuild" "${common[@]}" \
    -configuration Debug -sdk iphonesimulator -destination 'generic/platform=iOS Simulator' \
    -derivedDataPath "$WORK/simbuild" build-for-testing > "$WORK/test-build.log" 2>&1
  rc=$?
  set -e
  grep -E "error:|warning: .*Swift|BUILD|TEST BUILD" "$WORK/test-build.log" | grep -v "^note:" | tail -40 || true
  [ $rc -eq 0 ] || { echo "test-build failed (log: $WORK/test-build.log)" >&2; exit $rc; }
  echo "==> test-build passed in $(( $(date +%s) - t0 ))s"
  exit 0
fi

echo "==> [4/4] xcodebuild $CONFIG (iphoneos)"
t0=$(date +%s)
set +e
"$OAD_DIR/linux-bin/xcodebuild" "${common[@]}" \
  -configuration "$CONFIG" -sdk iphoneos -destination 'generic/platform=iOS' \
  -derivedDataPath "$WORK/build" build > "$WORK/build.log" 2>&1
rc=$?
set -e
grep -E "error:|BUILD" "$WORK/build.log" | tail -40 || true
[ $rc -eq 0 ] || { echo "build failed (log: $WORK/build.log)" >&2; exit $rc; }
echo "    xcodebuild: $(( $(date +%s) - t0 ))s"

APP="$WORK/build/Build/Products/${CONFIG}-iphoneos/Clio.app"
[ -d "$APP" ] || { echo "no Clio.app in $WORK/build/Build/Products/${CONFIG}-iphoneos" >&2; exit 1; }
STAGE=$(mktemp -d)
trap 'rm -rf "$STAGE"' EXIT
mkdir -p "$STAGE/Payload"
cp -a "$APP" "$STAGE/Payload/"
rm -f "$OUT/ClioV2-unsigned-$CONFIG.ipa"
(cd "$STAGE" && zip -qry "$OUT/ClioV2-unsigned-$CONFIG.ipa" Payload)
echo "==> $(du -h "$OUT/ClioV2-unsigned-$CONFIG.ipa" | cut -f1) $OUT/ClioV2-unsigned-$CONFIG.ipa ($(du -sh "$APP" | cut -f1) app) in $(( $(date +%s) - t_all ))s"
