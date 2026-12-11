#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 1 || $# -gt 2 || ( $# == 2 && $2 != ios-deps ) ]]; then
    echo "Usage: bash $0 /path/to/clio-go.tar [ios-deps]" >&2
    exit 2
fi
source_archive=$(realpath "$1")
probe_dir=$(cd -- "$(dirname -- "$0")" && pwd)
work_root=/home/lab/work-clio-go
mkdir -p "$work_root"
work=$(mktemp -d "$work_root/run.XXXXXX")
echo "Build directory: $work"

swift_bin=/home/lab/opt/swift-6.4.3/usr/bin
lld=/home/lab/.local/share/omarchy-apple-dev/swiftbuild/current/libexec/sweetpad/llvm
sdk_bundle=/home/lab/.swiftpm/swift-sdks/darwin.artifactbundle
export PROBE_SDK="$sdk_bundle/Developer/Platforms/iPhoneOS.platform/Developer/SDKs/iPhoneOS.sdk"
export PROBE_SWIFT_RESOURCES="$sdk_bundle/Developer/Toolchains/XcodeDefault.xctoolchain/usr/lib/swift"
export PROBE_CLANG="$swift_bin/clang"
export PROBE_LD="$work/bin/ld64.lld"
export PROBE_CC="$work/bin/ios-clang"
export PATH="$work/bin:/home/lab/opt/go1.27.5/bin:$swift_bin:/home/lab/.local/bin:$PATH"
export XDG_CACHE_HOME="$work_root/cache" GOCACHE="$work_root/cache/go" GOMODCACHE="$work_root/cache/gomod"
export GOPATH="$work_root/cache/gopath" TMPDIR="$work/tmp" GOTOOLCHAIN=local
unset MYGO_UPDATER_PRIVATE_KEY
mkdir -p "$work/bin" "$work/src" "$TMPDIR" "$XDG_CACHE_HOME"

test -f "$PROBE_SDK/SDKSettings.json"
test -d "$PROBE_SWIFT_RESOURCES/iphoneos"
test -x "$lld"
ln -s "$lld" "$PROBE_LD"

cat > "$PROBE_CC" <<'SH'
#!/usr/bin/env bash
exec "$PROBE_CLANG" -Qunused-arguments "-fuse-ld=$PROBE_LD" -mlinker-version=900 "$@"
SH

cat > "$work/bin/xcrun" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
if [[ ${1:-} == --sdk && ${2:-} == iphoneos ]]; then
    shift 2
fi
case "${1:-}" in
    --show-sdk-path) printf '%s\n' "$PROBE_SDK" ;;
    --show-sdk-version)
        exec python3 -c 'import json, sys; print(json.load(sys.stdin)["Version"])' < "$PROBE_SDK/SDKSettings.json" ;;
    --show-sdk-build-version)
        exec plutil -extract ProductBuildVersion raw "$PROBE_SDK/System/Library/CoreServices/SystemVersion.plist" ;;
    --find) [[ ${2:-} == clang ]] && printf '%s\n' "$PROBE_CC" ;;
    swiftc)
        shift
        for arg in "$@"; do
            if [[ $arg == -c ]]; then
                exec swiftc -resource-dir "$PROBE_SWIFT_RESOURCES" "$@"
            fi
        done
        exec swiftc -resource-dir "$PROBE_SWIFT_RESOURCES" "-use-ld=$PROBE_LD" -Xclang-linker -mlinker-version=900 "$@" ;;
    actool) shift; exec actool "$@" ;;
    nm) shift; exec llvm-nm -j "$@" ;;
    *) echo "Unsupported xcrun invocation: $*" >&2; exit 2 ;;
esac
SH
chmod +x "$PROBE_CC" "$work/bin/xcrun"

go version
swiftc --version
"$PROBE_LD" --version
actool --version
xcrun --sdk iphoneos --show-sdk-version
xcrun --sdk iphoneos --show-sdk-build-version

echo 'Preparing MyGo and the reading sample'
time git -c advice.detachedHead=false clone --quiet --branch v1.0.0-beta.9 --single-branch \
    "${MYGO_REPOSITORY:-https://github.com/egoist/mygo.git}" "$work/mygo"
git -C "$work/mygo" -c user.name=lllhr94 -c user.email=lllhr94@users.noreply.github.com \
    am "$probe_dir"/*.patch
tar -xf "$source_archive" -C "$work/src"

cd "$work/mygo"
echo 'Building the MyGo CLI'
time go build -o "$work/bin/mygo" ./cmd/mygo

verify_app() {
    local app=$1 executable headers
    executable=$(plutil -extract CFBundleExecutable raw "$app/Info.plist")
    test -f "$app/PrivacyInfo.xcprivacy"
    test ! -e "$app/embedded.mobileprovision"
    test ! -e "$app/_CodeSignature"
    headers=$(llvm-objdump --macho --private-headers "$app/$executable")
    if [[ $headers == *LC_CODE_SIGNATURE* ]]; then
        echo 'Unexpected code signature in the app executable' >&2
        exit 1
    fi
    file "$app/$executable"
    du -sb "$app"
}

cd "$work/src"
if [[ ${2:-} == ios-deps ]]; then
    source probes/ios-deps/build-variants.sh
else
    echo 'Building the unsigned iOS app'
    time mygo build -platform ios
    verify_app "$work/src/dist/ios-arm64/Clio Reading Probe.app"
fi
