#!/usr/bin/env bash
# Makes a fresh Ubuntu virtual machine the build machine of the repository
# (docs/ops/ci-runner.md). Runs inside it, as a user with sudo, with the
# registration token on stdin; again it changes nothing that is in place.
#   setup.sh <owner/repository> <how many jobs at once>
set -euo pipefail
REPO=$1 COUNT=$2
HERE=$(cd "$(dirname "$0")" && pwd)
# The data disk: the system one is 20 GB.
DATA=$(findmnt -rno TARGET "$(findmnt -rno SOURCE /var/lib/docker | sed 's/\[.*//')" | grep '^/mnt/')
VERSION=2.339.1
SHA256=e281e58381a03c67a5f4387b0323ac57c879e24872a46e14570b1ef0690f49d0
[ "$(uname -m)" = aarch64 ] || { echo "the checksum is of the arm64 runner" >&2; exit 1; }
IFS= read -r TOKEN

# colima gives the machine's DNS an address of its own that a second start
# does not add: without it nothing resolves, and the start waits for minutes.
sudo install -d /etc/systemd/system/dnsmasq.service.d
sudo tee /etc/systemd/system/dnsmasq.service.d/10-address.conf >/dev/null <<'EOF'
[Unit]
After=network-online.target
Wants=network-online.target
[Service]
ExecStartPre=-/usr/sbin/ip address add 192.168.5.3/24 dev eth0
EOF
sudo systemctl daemon-reload
systemctl is-active -q dnsmasq || sudo systemctl restart dnsmasq

sudo apt-get update -qq
sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq \
	make gcc g++ libc6-dev jq unzip zip xz-utils ffmpeg nodejs rsync >/dev/null

id ci >/dev/null 2>&1 || sudo useradd --create-home --home-dir "$DATA/ci" --shell /bin/bash --groups docker ci
sudo chmod 0755 "$DATA/ci"
# What Go builds goes to the data disk too: three jobs at once fill the system one.
sudo -u ci mkdir -p "$DATA/ci/tmp"
sudo -u ci mkdir -p "$DATA/ci/.config/go"
echo "GOTMPDIR=$DATA/ci/tmp" | sudo -u ci tee "$DATA/ci/.config/go/env" >/dev/null
sudo install -d -m 0755 /etc/pluma-ci
echo "$REPO" | sudo tee /etc/pluma-ci/repository >/dev/null
sudo install -m 0755 "$HERE/guard.sh" /etc/pluma-ci/guard.sh
sudo install -m 0755 "$HERE/tidy.sh" /etc/pluma-ci/tidy.sh
# What is deleted inside goes back to the Mac only by a trim: without one the
# file of the disk grows to its limit and stays there (89 GB of empty space on
# 2026-12-28). The system's weekly fstrim.timer reads /etc/fstab, where the
# data disk is not.
sudo tee /etc/systemd/system/pluma-trim.service >/dev/null <<EOF
[Unit]
Description=Give the freed space of the data disk back to the Mac
[Service]
Type=oneshot
ExecStart=/usr/sbin/fstrim -v $DATA
Nice=19
IOSchedulingClass=idle
EOF
sudo tee /etc/systemd/system/pluma-trim.timer >/dev/null <<'EOF'
[Unit]
Description=Trim the data disk soon after a start, then every three hours
[Timer]
OnBootSec=3min
OnUnitActiveSec=3h
[Install]
WantedBy=timers.target
EOF
sudo systemctl daemon-reload
sudo systemctl enable --now pluma-trim.timer

archive=$DATA/actions-runner-$VERSION.tar.gz
if ! echo "$SHA256  $archive" | sudo sha256sum -c --status 2>/dev/null; then
	sudo curl -fsSL -o "$archive" "https://github.com/actions/runner/releases/download/v$VERSION/actions-runner-linux-arm64-$VERSION.tar.gz"
	echo "$SHA256  $archive" | sudo sha256sum -c --quiet
fi
for i in $(seq "$COUNT"); do
	dir=$DATA/ci/runner-$i
	[ -e "$dir/.runner" ] && continue
	sudo -u ci mkdir -p "$dir"
	sudo -u ci tar -xzf "$archive" -C "$dir"
	[ "$i" != 1 ] || (cd "$dir" && sudo ./bin/installdependencies.sh >/dev/null)
	# Each has its own compose project: two end-to-end runs do not meet.
	sudo -u ci tee "$dir/.env" >/dev/null <<-EOF
		LANG=C.UTF-8
		ACTIONS_RUNNER_HOOK_JOB_STARTED=/etc/pluma-ci/guard.sh
		ACTIONS_RUNNER_HOOK_JOB_COMPLETED=/etc/pluma-ci/tidy.sh
		E2E_PROJECT=pluma-e2e-$i
	EOF
	(cd "$dir" && sudo -u ci ./config.sh --unattended --url "https://github.com/$REPO" --token "$TOKEN" \
		--name "pluma-mac-$i" --labels pluma-mac --work _work --replace >/dev/null)
	(cd "$dir" && sudo ./svc.sh install ci >/dev/null)
done
for i in $(seq "$COUNT"); do (cd "$DATA/ci/runner-$i" && sudo ./svc.sh start >/dev/null); done
echo "$COUNT runners of $REPO are up"
