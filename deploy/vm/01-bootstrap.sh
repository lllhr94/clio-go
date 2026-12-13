#!/usr/bin/env bash
# Clio VM bootstrap, phase A: base system only. Run as root (sudo) on a fresh Debian 13.
# Safe to run more than once. Installs the admin key first, then turns SSH key-only; keep
# the current session open and check key login from a second terminal before closing it.
set -euo pipefail

ADMIN_USER="${ADMIN_USER:-clioadmin}"
ADMIN_PUBKEY="${ADMIN_PUBKEY:?set ADMIN_PUBKEY to the admin public key}"

echo "== 1/6 apt sources -> Tsinghua mirror (incl. security)"
cat >/etc/apt/sources.list.d/debian.sources <<'EOF'
Types: deb
URIs: https://mirrors.tuna.tsinghua.edu.cn/debian
Suites: trixie trixie-updates
Components: main contrib non-free non-free-firmware
Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg

Types: deb
URIs: https://mirrors.tuna.tsinghua.edu.cn/debian-security
Suites: trixie-security
Components: main contrib non-free non-free-firmware
Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg
EOF
# The installer writes the classic file; keep it as a backup so apt does not read both.
if [ -s /etc/apt/sources.list ]; then
  mv /etc/apt/sources.list /etc/apt/sources.list.installer-backup
fi

echo "== 2/6 update and base packages"
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get -y full-upgrade
apt-get -y install ca-certificates curl gnupg nftables unattended-upgrades \
  sudo locales jq rsync python3-yaml

echo "== 3/6 automatic security updates"
cat >/etc/apt/apt.conf.d/20auto-upgrades <<'EOF'
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
EOF
systemctl enable --now unattended-upgrades

echo "== 4/6 time zone and locale (Asia/Shanghai, NTP keeps the clock in UTC)"
timedatectl set-timezone Asia/Shanghai
sed -i 's/^# *en_US.UTF-8 UTF-8/en_US.UTF-8 UTF-8/' /etc/locale.gen
locale-gen
update-locale LANG=en_US.UTF-8
timedatectl set-ntp true

echo "== 5/6 admin SSH key"
install -d -m 700 -o "$ADMIN_USER" -g "$ADMIN_USER" "/home/$ADMIN_USER/.ssh"
AUTH="/home/$ADMIN_USER/.ssh/authorized_keys"
touch "$AUTH"
grep -qxF "$ADMIN_PUBKEY" "$AUTH" || echo "$ADMIN_PUBKEY" >>"$AUTH"
chown "$ADMIN_USER:$ADMIN_USER" "$AUTH"
chmod 600 "$AUTH"

echo "== 6/6 SSH: key-only (after the key is in place), no root, only the admin user"
printf "PasswordAuthentication no\nKbdInteractiveAuthentication no\nPermitRootLogin no\nAllowUsers %s\n" "$ADMIN_USER" > /etc/ssh/sshd_config.d/10-clio.conf
sshd -t && systemctl reload ssh
sshd -T | grep -E '^(passwordauthentication|kbdinteractiveauthentication|permitrootlogin|allowusers) '

echo "== done"
timedatectl | sed -n '1,6p'
