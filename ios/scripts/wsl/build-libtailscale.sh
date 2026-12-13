#!/usr/bin/env bash
# Cross-compile tailscale/libtailscale (BSD-3-Clause) into an iOS arm64 static
# library inside the clio-ios-nvme WSL distro. Re-running with the same pinned
# commit reuses the cached result.
#
# Usage: build-libtailscale.sh [--force]
# Output: $CLIO_IOS_CACHE/libtailscale/<commit>/{libtailscale_ios.a,tailscale.h}
#
# The device library is built with ts_omit_logtail so nothing is uploaded to
# log.tailscale.com (ADR-0006). The simulator uses a stub instead (see
# Packages/ClioKit/Sources/CTailscale/simulator_stub.c).
set -euo pipefail

LIBTAILSCALE_REPO="${LIBTAILSCALE_REPO:-https://github.com/tailscale/libtailscale.git}"
LIBTAILSCALE_COMMIT="${LIBTAILSCALE_COMMIT:-6e39932dde8ba75d13a79281cb0792d78e74e79f}"
IOS_MIN="${IOS_MIN:-26.0}"

CLIO_IOS_CACHE="${CLIO_IOS_CACHE:-$HOME/clio-v2/cache}"
SWIFT_BIN="${SWIFT_BIN:-$HOME/opt/swift-6.4.3/usr/bin}"
GO_BIN="${GO_BIN:-$HOME/opt/go1.27.5/bin}"
LLD="${LLD:-$HOME/.local/share/omarchy-apple-dev/swiftbuild/current/libexec/sweetpad/llvm}"
SDK="${SDK:-$HOME/.swiftpm/swift-sdks/darwin.artifactbundle/Developer/Platforms/iPhoneOS.platform/Developer/SDKs/iPhoneOS.sdk}"

FORCE=0
[ "${1:-}" = "--force" ] && FORCE=1

out="$CLIO_IOS_CACHE/libtailscale/$LIBTAILSCALE_COMMIT"
if [ "$FORCE" -eq 0 ] && [ -f "$out/libtailscale_ios.a" ] && [ -f "$out/tailscale.h" ]; then
  echo "==> libtailscale $LIBTAILSCALE_COMMIT already built: $out"
  exit 0
fi

for f in "$SDK/SDKSettings.json" "$SWIFT_BIN/clang" "$SWIFT_BIN/llvm-ar" "$GO_BIN/go" "$LLD"; do
  [ -e "$f" ] || { echo "missing tool or SDK: $f" >&2; exit 1; }
done

work="$CLIO_IOS_CACHE/libtailscale-work"
src="$work/src"
bin="$work/bin"
mkdir -p "$work" "$bin" "$out"

if [ ! -d "$src/.git" ]; then
  git clone --quiet "$LIBTAILSCALE_REPO" "$src"
fi
if ! git -C "$src" cat-file -e "$LIBTAILSCALE_COMMIT^{commit}" 2>/dev/null; then
  git -C "$src" fetch --quiet origin
fi
git -C "$src" -c advice.detachedHead=false checkout --quiet --force "$LIBTAILSCALE_COMMIT"
git -C "$src" clean -fdxq

ln -sf "$LLD" "$bin/ld64.lld"
cat > "$bin/ios-clang" <<SH
#!/usr/bin/env bash
exec "$SWIFT_BIN/clang" -target arm64-apple-ios$IOS_MIN -isysroot "$SDK" \\
  -Qunused-arguments -fuse-ld="$bin/ld64.lld" -mlinker-version=900 "\$@"
SH
chmod +x "$bin/ios-clang"

export PATH="$GO_BIN:$SWIFT_BIN:$PATH"
export GOTOOLCHAIN=local
export GOCACHE="$CLIO_IOS_CACHE/go-build" GOMODCACHE="$CLIO_IOS_CACHE/go-mod" GOPATH="$CLIO_IOS_CACHE/gopath"
export GOFLAGS=-mod=mod
export CGO_ENABLED=1 GOOS=ios GOARCH=arm64 CC="$bin/ios-clang"

echo "==> go $(go version | awk '{print $3}'), libtailscale $LIBTAILSCALE_COMMIT, iOS $IOS_MIN"
t0=$(date +%s)
(cd "$src" && go build -trimpath \
  -tags ios,ts_omit_logtail \
  -ldflags "-s -w -extar=$SWIFT_BIN/llvm-ar" \
  -buildmode=c-archive \
  -o "$work/libtailscale_ios.a" .)
t1=$(date +%s)

# Keep the hand-written public header: the generated one only adds cgo noise.
cp "$work/libtailscale_ios.a" "$out/libtailscale_ios.a"
cp "$src/tailscale.h" "$out/tailscale.h"
cp "$src/LICENSE" "$out/LICENSE"
echo "$LIBTAILSCALE_COMMIT" > "$out/COMMIT"

echo "==> built in $((t1 - t0))s: $(du -h "$out/libtailscale_ios.a" | cut -f1) $out/libtailscale_ios.a"
"$SWIFT_BIN/llvm-objdump" --macho --private-headers "$work/libtailscale_ios.a" 2>/dev/null \
  | awk '/LC_BUILD_VERSION/{f=1} f&&/platform/{print "    platform: " $2; exit}' || true
"$SWIFT_BIN/llvm-nm" -g "$out/libtailscale_ios.a" 2>/dev/null | grep -c ' T _tailscale_' \
  | xargs -I{} echo "    exported tailscale_* symbols: {}"
if strings "$out/libtailscale_ios.a" | grep -q 'log.tailscale.com'; then
  echo "    note: the string log.tailscale.com is present (constants only; upload code is omitted by ts_omit_logtail)"
fi
