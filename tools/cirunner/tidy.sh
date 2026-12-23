#!/usr/bin/env bash
# Runs on the build machine after every job: once the disk is two thirds full,
# what no build has used for three days goes, then for a day, for six hours and
# for two, until it is not. Caches are what makes the machine fast, so they
# stay as long as there is room; on 2026-12-23 six hours filled the disk. What
# is younger than two hours may belong to a job that runs now.
set -uo pipefail
full() {
	local used
	used=$(df --output=pcent /var/lib/docker | tail -n 1 | tr -dc '0-9')
	[ "${used:-0}" -ge 66 ]
}
# A cancelled job leaves what Go was building: gigabytes each time.
find "$HOME/tmp" -mindepth 1 -maxdepth 1 -name 'go-*' -mmin +120 -exec rm -rf {} + 2>/dev/null
full || exit 0
docker volume prune -f >/dev/null
for hours in 72 24 6 2; do
	docker image prune -af --filter "until=${hours}h" >/dev/null
	docker builder prune -af --filter "until=${hours}h" >/dev/null
	# Go marks what a build takes from its cache, at most once an hour
	# (cmd/go/internal/cache), and itself drops only what is five days old.
	find "${GOCACHE:-$HOME/.cache/go-build}" -type f -mmin "+$((hours * 60))" -delete 2>/dev/null
	full || exit 0
done
exit 0
