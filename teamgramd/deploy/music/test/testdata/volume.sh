#!/usr/bin/env bash
# Run by TestVolume in a privileged container: host.sh with the real tools of
# the file system. systemd and iptables are not in the image: a stub mounts
# what the mount unit says, another keeps the rules in a file.
set -euo pipefail
trap 'echo "FAIL: line $LINENO: $BASH_COMMAND"' ERR
fail() {
	echo "FAIL: $*"
	exit 1
}

mkdir -p /stubs /metrics /sys_net/pluma/statistics
echo 1000 >/sys_net/pluma/statistics/tx_bytes
echo 2000 >/sys_net/pluma/statistics/rx_bytes
export SYS_CLASS_NET=/sys_net PATH=/stubs:$PATH
cat >/stubs/systemctl <<'EOF'
#!/usr/bin/env bash
if [[ $* == "enable --now "*.mount ]]; then
	unit=/etc/systemd/system/$3
	what=$(sed -n 's/^What=//p' "$unit") where=$(sed -n 's/^Where=//p' "$unit") options=$(sed -n 's/^Options=//p' "$unit")
	mountpoint -q "$where" || mount -t ext4 -o "$options" "$what" "$where"
fi
EOF
cat >/stubs/iptables <<'EOF'
#!/usr/bin/env bash
touch /rules
op=$1 rule="${*:3}"
case $op in
-C) grep -qxF -- "$rule" /rules ;;
-D) grep -vxF -- "$rule" /rules >/rules.new || true; mv /rules.new /rules ;;
-I) { echo "$rule"; cat /rules; } >/rules.new; mv /rules.new /rules ;;
*) exit 2 ;;
esac
EOF
chmod +x /stubs/*

host=/repo/deploy/music/host.sh
printf 'SIZE_GIB=1\nIMAGE=/var/lib/pluma-music/volume.img\n' >/etc/pluma-music.env
bash $host install
mountpoint -q /srv/pluma-music || fail "not mounted"

# The file has all its blocks before anything is written.
image=/var/lib/pluma-music/volume.img
[ "$(stat -c %s $image)" = $((1 << 30)) ] || fail "the size of the file"
[ $(($(stat -c %b $image) * $(stat -c %B $image))) -ge $((1 << 30)) ] || fail "the file is sparse: $(stat -c %b $image) blocks"

# The writers: root in files, the user of the videos in clips and only there.
echo track >/srv/pluma-music/files/track
setpriv --reuid 65532 --regid 65532 --clear-groups sh -c 'echo clip >/srv/pluma-music/clips/clip' || fail "the videos cannot be written"
echo secret >/srv/pluma-music/engine/accounts.db
if setpriv --reuid 65532 --regid 65532 --clear-groups cat /srv/pluma-music/engine/accounts.db 2>/dev/null; then fail "the engine's data are open"; fi

# It stops at its size, and the disk of the host does not grow. What the host holds of the volume is asked, not
# how much of the disk is free: others write to the disk of a build machine at the same time.
held() { du -xsB1 /var/lib/pluma-music /srv | awk '{ sum += $1 } END { print sum }'; }
before=$(held)
if dd if=/dev/zero of=/srv/pluma-music/files/big bs=1M count=2048 2>/tmp/dd; then fail "2 GiB on a volume of one"; fi
grep -q 'No space left' /tmp/dd || fail "dd: $(cat /tmp/dd)"
sync
after=$(held)
[ $((after - before)) -lt $((64 << 20)) ] || fail "the disk of the host lost $((after - before)) bytes"

# The metrics of a full volume.
bash $host rules up
bash $host stat /metrics/m.prom
for want in 'pluma_music_volume_mounted 1' 'pluma_music_rules_up 1' \
	'pluma_tunnel_transmit_bytes_total{interface="pluma"} 1000' 'pluma_tunnel_capacity_bytes{interface="pluma"} 7125000'; do
	grep -qxF "$want" /metrics/m.prom || fail "no $want in $(cat /metrics/m.prom)"
done
# Some kernels leave a few blocks that a writer can no longer have.
avail=$(sed -n 's/^pluma_music_volume_avail_bytes //p' /metrics/m.prom)
[ -n "$avail" ] && [ "$avail" -lt $((1 << 20)) ] || fail "a full volume has '$avail' bytes free"
grep -q '^pluma_music_volume_used_bytes{dir="files"} [1-9]' /metrics/m.prom || fail "the directories are not counted"
[ "$(ls /metrics)" = m.prom ] || fail "left in the directory of the metrics: $(ls /metrics)"

# Installed again nothing changes, and the rules are there once.
rm /srv/pluma-music/files/big
bash $host install
[ "$(cat /srv/pluma-music/files/track)" = track ] || fail "the second install lost a file"
bash $host rules up
[ "$(wc -l </rules)" = 6 ] || fail "the rules: $(cat /rules)"
[ "$(head -n 1 /rules)" = "-s 172.30.50.0/24 -d 172.30.50.0/24 -j RETURN" ] || fail "the containers do not see each other: $(cat /rules)"
bash $host rules down
[ ! -s /rules ] || fail "rules left: $(cat /rules)"

# Without the volume the directories are there and closed, to root too.
umount /srv/pluma-music
for d in files engine ytdlp clips; do
	[ -d /srv/pluma-music/$d ] || fail "no $d without the volume"
	if touch /srv/pluma-music/$d/x 2>/dev/null; then fail "$d can be written without the volume"; fi
done
bash $host stat /metrics/m.prom
grep -qxF 'pluma_music_volume_mounted 0' /metrics/m.prom || fail "the metric of a volume that is away"
grep -qxF 'pluma_music_rules_up 0' /metrics/m.prom || fail "the metric of rules that are not there"

# A disk without room for the volume.
echo SIZE_GIB=100000 >/etc/pluma-music.env
echo IMAGE=/var/lib/other/volume.img >>/etc/pluma-music.env
if bash $host install 2>/tmp/err; then fail "a volume larger than the disk"; fi
grep -q 'GiB free' /tmp/err || fail "$(cat /tmp/err)"
[ ! -e /var/lib/other/volume.img ] || fail "a volume was left"
echo ok
