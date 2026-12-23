#!/usr/bin/env bash
# Keeps the build machine on only while there is something to build
# (docs/ops/ci-runner.md). Runs on the Mac, every minute, by launchd:
#   watch.sh <owner/repository> <colima profile>
#   watch.sh install <owner/repository> <colima profile>
# A run that waits or goes on starts the machine; a quarter of an hour
# without one stops it. Jobs of a machine that is off wait in the queue.
set -euo pipefail
export PATH=/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin
IDLE=900
LABEL=chat.pluma.ci-machine

if [ "${1:-}" = install ]; then
	repo=$2 profile=$3
	dir="$HOME/Library/Application Support/pluma-ci"
	plist=$HOME/Library/LaunchAgents/$LABEL.plist
	mkdir -p "$dir" "$(dirname "$plist")"
	# A copy: the checkout may be on any branch.
	install -m 0755 "$0" "$dir/watch.sh"
	cat >"$plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>$LABEL</string>
<key>ProgramArguments</key><array>
<string>/bin/bash</string><string>$dir/watch.sh</string><string>$repo</string><string>$profile</string>
</array>
<key>StartInterval</key><integer>60</integer>
<key>RunAtLoad</key><true/>
<key>AbandonProcessGroup</key><true/>
<key>StandardOutPath</key><string>$dir/watch.log</string>
<key>StandardErrorPath</key><string>$dir/watch.log</string>
</dict></plist>
EOF
	launchctl bootout "gui/$(id -u)/$LABEL" 2>/dev/null || true
	launchctl bootstrap "gui/$(id -u)" "$plist"
	echo "installed: $plist"
	exit 0
fi

repo=$1 profile=$2
dir="$HOME/Library/Application Support/pluma-ci"
seen=$dir/busy
mkdir -p "$dir"

running() { colima status --profile "$profile" >/dev/null 2>&1; }

# Without an answer nothing changes: a machine is not stopped in the middle
# of a run because the network is away.
count=0
for status in queued pending in_progress; do
	n=$(gh api "repos/$repo/actions/runs?status=$status&per_page=1" --jq .total_count) || exit 0
	count=$((count + n))
done

if [ "$count" -gt 0 ]; then
	touch "$seen"
	if ! running; then
		echo "$(date '+%F %T') start: $count runs"
		colima start --profile "$profile" >/dev/null 2>&1 || echo "$(date '+%F %T') the machine did not start"
	fi
	exit 0
fi
[ -e "$seen" ] || touch "$seen"
if running && [ $(($(date +%s) - $(stat -f %m "$seen"))) -ge "$IDLE" ]; then
	echo "$(date '+%F %T') stop"
	colima stop --profile "$profile" >/dev/null 2>&1
fi
