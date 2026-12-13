#!/bin/bash
set -euo pipefail
umask 022

if [[ $(id -u) != 0 ]]; then
  echo 'Run this installer as root.' >&2
  exit 1
fi

source_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
export PATH="/opt/node/current/bin:$PATH"
if [[ $(/opt/node/current/bin/node -p 'process.versions.node.split(".")[0]') != 26 ]]; then
  echo 'Install Node.js 26 under /opt/node/current.' >&2
  exit 1
fi

if ! id clio-brain >/dev/null 2>&1; then
  adduser --system --group --home /var/lib/clio-brain --no-create-home clio-brain
fi
install -d -m 0700 -o clio-brain -g clio-brain /var/lib/clio-brain
install -d -m 0755 /etc/clio /opt/clio-brain/releases
env_file=/etc/clio/brain.env
if [[ ! -e $env_file && ! -L $env_file ]]; then
  (umask 077; printf 'DEEPSEEK_API_KEY=\n# CLIO_BRAIN_HOST=\n' > "$env_file")
fi
if [[ -L $env_file || ! -f $env_file || $(stat -c '%u:%a' "$env_file") != 0:600 ]]; then
  echo 'The environment file must be a root-owned regular file with mode 0600.' >&2
  exit 1
fi

release=$(mktemp -d /opt/clio-brain/releases/release.XXXXXXXX)
trap 'if [[ $release == /opt/clio-brain/releases/release.* && ! -L $release ]]; then rm -rf -- "$release"; fi' EXIT
install -m 0644 "$source_dir/package.json" "$source_dir/pnpm-lock.yaml" "$source_dir/pnpm-workspace.yaml" "$release/"
install -d "$release/brain" "$release/protocol"
install -m 0644 "$source_dir/brain/package.json" "$release/brain/"
install -m 0644 "$source_dir/protocol/package.json" "$release/protocol/"
cp -R -- "$source_dir/brain/src" "$source_dir/brain/data" "$release/brain/"
cp -R -- "$source_dir/protocol/src" "$release/protocol/"

(
  cd -- "$release"
  package_manager=$(/opt/node/current/bin/node -p 'require("./package.json").packageManager')
  npm exec --yes --ignore-scripts --package="$package_manager" -- \
    pnpm install --prod --frozen-lockfile --ignore-scripts
)
chmod 0755 "$release"
install -m 0644 "$source_dir/deploy/brain/clio-brain.service" /etc/systemd/system/clio-brain.service
install -m 0755 "$source_dir/deploy/brain/clio-brain.sh" /usr/local/bin/clio-brain
ln -s -- "$release" "$release/current"
mv -Tf -- "$release/current" /opt/clio-brain/current
trap - EXIT

systemctl daemon-reload
systemctl enable clio-brain.service
systemctl restart clio-brain.service
