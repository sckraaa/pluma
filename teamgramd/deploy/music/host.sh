#!/usr/bin/env bash
# The host's part of the music section (task 133, docs/ops/music.md): the
# volume of a hard size for everything the music writes, the slice of its
# containers, the rules that keep them off the house's network, and the
# metrics of the volume and of the tunnel to the edge.
#
#   host.sh [--dry-run DIR] install    make or bring up to date, safe to repeat
#   host.sh [--dry-run DIR] uninstall  undo it; the volume's file is kept
#   host.sh check                      say what is in place
#   host.sh rules up|down              run by pluma-music-rules.service
#   host.sh stat FILE                  run by pluma-music-stat.timer
#
# /etc/pluma-music.env, written by the first install and read by the others:
#
#   SIZE_GIB=40        the size of the volume (the decision of the owner,
#                      2026-12-21: 20 for the sound, 10 for the videos, the
#                      rest for the engine's data and reserve)
#   IMAGE=/var/lib/pluma-music/volume.img
#   SUBNET=172.30.50.0/24   MUSIC_SUBNET of .env
#   TUNNEL=pluma            the interface whose load is measured
#   TUNNEL_MBIT=57          what the line of the house sends at most
#                      (measured 2026-11-14, ADR 0061)
#
# The volume is a file system in a file of its size, mounted at
# /srv/pluma-music: the disk needs no new partition, and what is written there
# cannot grow past the file whatever goes wrong in the music. The file takes
# its whole size at once, so the messenger never meets a disk that the music
# filled later. Nothing on it is backed up but the engine's data.
#
# Docker starts after the volume but does not need it: without it the
# messenger starts as always, the containers see empty directories nobody can
# write to, and the music alone does not work (MusicVolumeNotMounted).
#
# --dry-run DIR changes nothing on the host: the files go under DIR as they
# would go under /, and the commands that would change the host are written to
# DIR/commands.
set -euo pipefail

usage() {
	sed -n '2,/^set -euo/p' "$SELF" | sed '$d; s/^# \{0,1\}//'
	exit 2
}

SELF=$(readlink -f -- "$0" 2>/dev/null) || SELF=
if ! grep -q "^# The host's part of the music section" "$SELF" 2>/dev/null; then
	echo "host.sh: run it as a file (bash host.sh ...), not from standard input" >&2
	exit 2
fi
HERE=$(dirname "$SELF")

DRY=
if [ "${1:-}" = --dry-run ]; then
	[ $# -ge 2 ] || usage
	mkdir -p "$2"
	DRY=$(cd "$2" && pwd)
	shift 2
fi

MOUNT=/srv/pluma-music
# The names systemd gives the unit of MOUNT (systemd-escape -p).
MOUNT_UNIT='srv-pluma\x2dmusic.mount'
UNITS=/etc/systemd/system
ENV_FILE=/etc/pluma-music.env
# Installed for the units: they run it whatever the checkout of /opt/pluma
# is at.
INSTALLED=/usr/local/sbin/pluma-music-host
# What the containers mount (.env.example, "Music"), and who writes there:
# the images of the services, of the engine and of its helper run as root,
# that of the videos as 65532.
DIRS=(files engine ytdlp clips)
CLIPS_UID=65532
# The networks the containers have no business with: the house's, the
# tunnels', Docker's own, link-local (the metadata of clouds) and shared
# address space.
PRIVATE=(10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 169.254.0.0/16 100.64.0.0/10)
# The disk of the image keeps at least this much free, percent: below it
# DiskSpaceLow fires.
KEEP_FREE=15

SIZE_GIB=40
IMAGE=/var/lib/pluma-music/volume.img
SUBNET=172.30.50.0/24
TUNNEL=pluma
TUNNEL_MBIT=57
if [ -r "$DRY$ENV_FILE" ]; then
	# shellcheck source=/dev/null
	. "$DRY$ENV_FILE"
fi

die() {
	echo "host.sh: $*" >&2
	exit 1
}

need_root() { [ -n "$DRY" ] || [ "$(id -u)" = 0 ] || die "run as root"; }

# A command that changes the host: run, or only written down on a dry run.
run() {
	if [ -n "$DRY" ]; then
		printf '%q ' "$@" | sed 's/ $//' >>"$DRY/commands"
		echo >>"$DRY/commands"
	else
		"$@"
	fi
}

# put MODE PATH writes standard input to PATH, on a dry run under DRY.
put() {
	local to=$DRY$2 tmp
	mkdir -p "$(dirname "$to")"
	tmp=$(mktemp "$to.XXXXXX")
	cat >"$tmp"
	chmod "$1" "$tmp"
	mv -f "$tmp" "$to"
}

mounted() { [ -z "$DRY" ] && mountpoint -q "$MOUNT"; }

check_settings() {
	[[ $SIZE_GIB =~ ^[0-9]+$ ]] && [ "$SIZE_GIB" -ge 1 ] || die "SIZE_GIB=$SIZE_GIB is no size"
	[[ $SUBNET =~ ^[0-9.]+/[0-9]+$ ]] || die "SUBNET=$SUBNET is no network"
	[[ $TUNNEL_MBIT =~ ^[0-9]+$ ]] || die "TUNNEL_MBIT=$TUNNEL_MBIT is no speed"
	[[ $IMAGE = /* ]] || die "IMAGE=$IMAGE is no path"
}

# make_image makes the file of the volume and the file system in it. A file
# that is there is left as it is: its size is changed by hand
# (docs/ops/music.md, "Том").
make_image() {
	if [ -e "$DRY$IMAGE" ]; then
		local have=$(($(wc -c <"$DRY$IMAGE") / 1024 / 1024 / 1024))
		[ "$have" = "$SIZE_GIB" ] || die "$IMAGE has $have GiB, not $SIZE_GIB: docs/ops/music.md, «Том», says how to change it"
		return
	fi
	run mkdir -p "$(dirname "$IMAGE")"
	if [ -z "$DRY" ]; then
		local total avail left
		read -r total avail < <(df -B1 --output=size,avail "$(dirname "$IMAGE")" | tail -n 1)
		left=$(((avail - SIZE_GIB * 1024 * 1024 * 1024) * 100 / total))
		[ "$left" -ge "$KEEP_FREE" ] ||
			die "the disk of $IMAGE has $((avail / 1024 / 1024 / 1024)) GiB free: with a volume of $SIZE_GIB GiB $left % would be left, at least $KEEP_FREE % must"
	fi
	# Under another name until it is whole, so that a run that was broken off
	# starts over. -m 0: no blocks are kept for root, the whole file is for
	# the music; nodiscard: mkfs would give the blocks of the file back.
	run rm -f "$IMAGE.new"
	run fallocate -l "${SIZE_GIB}G" "$IMAGE.new"
	run chmod 0600 "$IMAGE.new"
	run mkfs.ext4 -q -m 0 -E nodiscard -L pluma-music "$IMAGE.new"
	run mv "$IMAGE.new" "$IMAGE"
}

# make_mountpoint makes the directories the containers see while the volume
# is not mounted: they are there, so that no container fails to start for
# them (dfs serves every file of the messenger), and nobody can write to
# them, so that nothing lands on the messenger's disk.
make_mountpoint() {
	if mounted; then
		return
	fi
	local d
	for d in "${DIRS[@]}"; do
		run mkdir -p "$MOUNT/$d"
		run chattr +i "$MOUNT/$d"
	done
	run chattr +i "$MOUNT"
}

units() {
	put 0644 "$UNITS/$MOUNT_UNIT" <<-EOF
		# Written by teamgramd/deploy/music/host.sh.
		[Unit]
		Description=Volume of the music section of Pluma

		[Mount]
		What=$IMAGE
		Where=$MOUNT
		Type=ext4
		# No noexec: the YouTube helper runs yt-dlp from here.
		Options=loop,noatime,nodev,nosuid

		[Install]
		WantedBy=multi-user.target
	EOF
	# Wants, not Requires: a volume that does not mount must not keep the
	# messenger down.
	put 0644 "$UNITS/docker.service.d/20-pluma-music.conf" <<-EOF
		# Written by teamgramd/deploy/music/host.sh.
		[Unit]
		Wants=$MOUNT_UNIT
		After=$MOUNT_UNIT
	EOF
	put 0644 "$UNITS/music.slice" <"$HERE/../systemd/music.slice"
	put 0644 "$UNITS/pluma-music-rules.service" <<-EOF
		# Written by teamgramd/deploy/music/host.sh.
		[Unit]
		Description=Rules that keep the music containers off the private networks
		After=docker.service
		PartOf=docker.service

		[Service]
		Type=oneshot
		RemainAfterExit=yes
		ExecStart=$INSTALLED rules up
		ExecStop=$INSTALLED rules down

		[Install]
		WantedBy=docker.service
	EOF
	put 0644 "$UNITS/pluma-music-stat.service" <<-EOF
		# Written by teamgramd/deploy/music/host.sh.
		[Unit]
		Description=Metrics of the music volume and of the tunnel

		[Service]
		Type=oneshot
		ExecStart=$INSTALLED stat /var/lib/docker/volumes/pluma_node_textfile/_data/pluma_music.prom
	EOF
	put 0644 "$UNITS/pluma-music-stat.timer" <<-EOF
		# Written by teamgramd/deploy/music/host.sh.
		[Unit]
		Description=Metrics of the music volume and of the tunnel, every minute

		[Timer]
		OnBootSec=1min
		OnUnitActiveSec=1min
		AccuracySec=5s

		[Install]
		WantedBy=timers.target
	EOF
}

install_host() {
	need_root
	check_settings
	[ -f "$HERE/../systemd/music.slice" ] || die "install is run from the repository: bash teamgramd/deploy/music/host.sh install"
	if [ -z "$DRY" ]; then
		local c
		for c in fallocate mkfs.ext4 chattr iptables systemctl; do
			command -v "$c" >/dev/null || die "no $c"
		done
	fi
	if [ ! -e "$DRY$ENV_FILE" ]; then
		printf 'SIZE_GIB=%s\nIMAGE=%s\nSUBNET=%s\nTUNNEL=%s\nTUNNEL_MBIT=%s\n' \
			"$SIZE_GIB" "$IMAGE" "$SUBNET" "$TUNNEL" "$TUNNEL_MBIT" | put 0644 "$ENV_FILE"
	fi
	make_image
	make_mountpoint
	[ "$SELF" = "$INSTALLED" ] || run install -m 0755 "$SELF" "$INSTALLED"
	units
	run systemctl daemon-reload
	run systemctl enable --now "$MOUNT_UNIT"
	[ -n "$DRY" ] || mounted || die "$MOUNT is not mounted: systemctl status '$MOUNT_UNIT'"
	local d
	for d in "${DIRS[@]}"; do
		run mkdir -p "$MOUNT/$d"
	done
	run chown "$CLIPS_UID:$CLIPS_UID" "$MOUNT/clips"
	run chmod 0700 "$MOUNT/engine" "$MOUNT/ytdlp" "$MOUNT/clips"
	run systemctl enable -q pluma-music-rules.service pluma-music-stat.timer
	# restart: the rules of an earlier subnet go.
	run systemctl restart pluma-music-rules.service pluma-music-stat.timer
	if [ -n "$DRY" ]; then
		echo "dry run, nothing changed: $DRY"
	else
		echo "the music volume is at $MOUNT, $SIZE_GIB GiB"
	fi
}

uninstall_host() {
	need_root
	if mounted && command -v fuser >/dev/null && fuser -sm "$MOUNT"; then
		die "$MOUNT is in use: stop the containers of the music and dfs first (docs/ops/music.md, «Откат»)"
	fi
	run systemctl disable --now pluma-music-stat.timer pluma-music-rules.service
	run systemctl disable --now "$MOUNT_UNIT"
	run rm -f "$UNITS/$MOUNT_UNIT" "$UNITS/docker.service.d/20-pluma-music.conf" "$UNITS/music.slice" \
		"$UNITS/pluma-music-rules.service" "$UNITS/pluma-music-stat.service" "$UNITS/pluma-music-stat.timer" "$INSTALLED"
	run systemctl daemon-reload
	echo "undone; the volume is kept: $IMAGE, the settings: $ENV_FILE"
}

# The rules are in DOCKER-USER, which Docker asks before its own and keeps
# over its restarts. The containers see each other and the internet; the
# music service reaches the messenger's network by an interface of its own
# there, with an address of it. Their DNS goes to the host itself
# (docs/ops/home-server.md), which these rules are not about.
rules() { # up|down
	need_root
	check_settings
	local net
	drop_rules() {
		while iptables -C DOCKER-USER "$@" 2>/dev/null; do iptables -D DOCKER-USER "$@"; done
	}
	for net in "${PRIVATE[@]}"; do
		drop_rules -s "$SUBNET" -d "$net" -j DROP
	done
	drop_rules -s "$SUBNET" -d "$SUBNET" -j RETURN
	if [ "$1" = up ]; then
		# Docker makes the chain when it starts; without it the rules would
		# silently not be there.
		for net in "${PRIVATE[@]}"; do
			iptables -I DOCKER-USER -s "$SUBNET" -d "$net" -j DROP
		done
		iptables -I DOCKER-USER -s "$SUBNET" -d "$SUBNET" -j RETURN
	fi
}

rules_in_place() {
	local net
	iptables -C DOCKER-USER -s "$SUBNET" -d "$SUBNET" -j RETURN 2>/dev/null || return 1
	for net in "${PRIVATE[@]}"; do
		iptables -C DOCKER-USER -s "$SUBNET" -d "$net" -j DROP 2>/dev/null || return 1
	done
}

# stat_file writes the metrics for the textfile collector of node-exporter,
# which cannot see them itself: it is in a network of its own, and mounts
# made after its start do not show in it. The file is replaced at once.
#
#   pluma_music_volume_mounted            1 while the volume is mounted
#   pluma_music_volume_size_bytes         its size and what is free on it
#   pluma_music_volume_avail_bytes
#   pluma_music_volume_used_bytes{dir}    what each directory takes
#   pluma_music_rules_up                  1 while the rules are in place
#   pluma_tunnel_up{interface}            1 while the tunnel's interface exists
#   pluma_tunnel_transmit_bytes_total{interface}, pluma_tunnel_receive_bytes_total{interface}
#   pluma_tunnel_capacity_bytes{interface}  what the line sends at most, a second
#   pluma_music_stats_timestamp_seconds   when this file was written
stat_file() { # FILE
	local out=$1 tmp up=0 rules_up=0 size avail d sys=${SYS_CLASS_NET:-/sys/class/net}
	[ -d "$(dirname "$out")" ] || die "no $(dirname "$out"): has node-exporter ever run?"
	mountpoint -q "$MOUNT" && up=1
	rules_in_place && rules_up=1
	tmp=$(mktemp "$out.XXXXXX")
	# shellcheck disable=SC2064 # the name now, not when it runs
	trap "rm -f '$tmp'" EXIT
	gauge() { printf '# HELP %s %s\n# TYPE %s %s\n' "$1" "$2" "$1" "${3:-gauge}"; }
	{
		gauge pluma_music_volume_mounted "Whether the volume of the music is mounted."
		echo "pluma_music_volume_mounted $up"
		if [ "$up" = 1 ]; then
			read -r size avail < <(df -B1 --output=size,avail "$MOUNT" | tail -n 1)
			gauge pluma_music_volume_size_bytes "The size of the volume of the music."
			echo "pluma_music_volume_size_bytes $size"
			gauge pluma_music_volume_avail_bytes "What is free on the volume of the music."
			echo "pluma_music_volume_avail_bytes $avail"
			gauge pluma_music_volume_used_bytes "What a directory of the volume of the music takes."
			for d in "${DIRS[@]}"; do
				# Files come and go while they are counted: that is no error.
				size=$(du -s -B1 "$MOUNT/$d" 2>/dev/null | cut -f1) || true
				[ -z "$size" ] || echo "pluma_music_volume_used_bytes{dir=\"$d\"} $size"
			done
		fi
		gauge pluma_music_rules_up "Whether the rules that keep the music containers off the private networks are in place."
		echo "pluma_music_rules_up $rules_up"
		gauge pluma_tunnel_up "Whether the interface of the tunnel exists."
		if [ -d "$sys/$TUNNEL" ]; then
			echo "pluma_tunnel_up{interface=\"$TUNNEL\"} 1"
			gauge pluma_tunnel_transmit_bytes_total "Bytes sent into the tunnel." counter
			echo "pluma_tunnel_transmit_bytes_total{interface=\"$TUNNEL\"} $(cat "$sys/$TUNNEL/statistics/tx_bytes")"
			gauge pluma_tunnel_receive_bytes_total "Bytes received from the tunnel." counter
			echo "pluma_tunnel_receive_bytes_total{interface=\"$TUNNEL\"} $(cat "$sys/$TUNNEL/statistics/rx_bytes")"
		else
			echo "pluma_tunnel_up{interface=\"$TUNNEL\"} 0"
		fi
		gauge pluma_tunnel_capacity_bytes "Bytes a second the line of the house sends at most (TUNNEL_MBIT)."
		echo "pluma_tunnel_capacity_bytes{interface=\"$TUNNEL\"} $((TUNNEL_MBIT * 1000000 / 8))"
		gauge pluma_music_stats_timestamp_seconds "When these metrics were written."
		echo "pluma_music_stats_timestamp_seconds $(date +%s)"
	} >"$tmp"
	chmod 0644 "$tmp"
	mv -f "$tmp" "$out"
	trap - EXIT
}

check_host() {
	need_root
	local bad=0
	say() { # ok|BAD text
		printf '%-4s %s\n' "$1" "$2"
		[ "$1" = ok ] || bad=1
	}
	if mounted; then
		say ok "$MOUNT is mounted: $(df -h --output=size,avail,pcent "$MOUNT" | tail -n 1 | tr -s ' ') (size, free, used)"
	else
		say BAD "$MOUNT is not mounted: systemctl status '$MOUNT_UNIT'"
	fi
	if rules_in_place; then say ok "the rules of $SUBNET are in place"; else say BAD "no rules of $SUBNET in DOCKER-USER: systemctl restart pluma-music-rules"; fi
	if systemctl is-active -q pluma-music-stat.timer; then say ok "the metrics are written"; else say BAD "pluma-music-stat.timer is not active"; fi
	if [ "$(systemctl show -p MemoryMax --value music.slice)" != infinity ]; then say ok "music.slice: $(systemctl show -p MemoryMax --value music.slice) bytes at most"; else say BAD "music.slice has no limit"; fi
	return "$bad"
}

case ${1:-} in
install) [ $# = 1 ] || usage; install_host ;;
uninstall) [ $# = 1 ] || usage; uninstall_host ;;
check) [ $# = 1 ] || usage; check_host ;;
rules)
	case ${2:-} in
	up | down) [ $# = 2 ] || usage; rules "$2" ;;
	*) usage ;;
	esac
	;;
stat) [ $# = 2 ] || usage; stat_file "$2" ;;
*) usage ;;
esac
