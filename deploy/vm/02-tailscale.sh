#!/usr/bin/env bash
# Clio VM phase B1: admin sudo, wait for NTP, Tailscale without log upload. Run as root.
# Joining Headscale is done afterwards with a pre-auth key piped in from the VPS.
set -euo pipefail
ADMIN_USER="${ADMIN_USER:-clioadmin}"
echo "== passwordless sudo for $ADMIN_USER (full admin; documented in README)"
printf '%s ALL=(ALL:ALL) NOPASSWD: ALL\n' "$ADMIN_USER" > /etc/sudoers.d/10-clioadmin
chmod 440 /etc/sudoers.d/10-clioadmin
visudo -cf /etc/sudoers.d/10-clioadmin

echo "== wait for NTP before time-sync.target"
systemctl enable systemd-time-wait-sync.service

echo "== tailscale repo + package"
curl -fsSL https://pkgs.tailscale.com/stable/debian/trixie.noarmor.gpg -o /usr/share/keyrings/tailscale-archive-keyring.gpg
curl -fsSL https://pkgs.tailscale.com/stable/debian/trixie.tailscale-keyring.list -o /etc/apt/sources.list.d/tailscale.list
apt-get update -qq
DEBIAN_FRONTEND=noninteractive apt-get install -y -qq tailscale >/dev/null

echo "== no log upload to Tailscale Inc."
sed -i 's/^FLAGS=.*/FLAGS="--no-logs-no-support"/' /etc/default/tailscaled
grep -q '^TS_NO_LOGS_NO_SUPPORT=' /etc/default/tailscaled || echo 'TS_NO_LOGS_NO_SUPPORT=true' >> /etc/default/tailscaled
systemctl restart tailscaled
cat /etc/default/tailscaled | grep -v '^#' | grep -v '^$'
tailscale version | head -1
tailscale status 2>&1 | head -2 || true
