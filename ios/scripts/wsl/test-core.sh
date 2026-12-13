#!/usr/bin/env bash
# Run the ClioCore unit tests with Linux Swift inside the WSL distro.
# ClioCore is Foundation-only, so the protocol client is tested without a Mac.
#
# Usage: test-core.sh <ios-dir-as-wsl-path> [swift test args...]
set -euo pipefail

src="${1:?usage: test-core.sh <ios dir> [swift test args]}"
shift
SWIFT_BIN="${SWIFT_BIN:-$HOME/opt/swift-6.4.3/usr/bin}"
work="${CLIO_IOS_WORK:-$HOME/clio-v2}/core"

mkdir -p "$work"
rsync -a --delete --exclude .build "$src/Packages/ClioCore/" "$work/"
cd "$work"
export PATH="$SWIFT_BIN:$PATH"
echo "==> $(swift --version 2>/dev/null | head -n1)"
swift test "$@"
