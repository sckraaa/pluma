#!/usr/bin/env bash
# Runs on the build machine after every job: once the disk is two thirds full,
# what no build has used for three days goes. Caches are what makes the
# machine fast, so they stay until then.
set -uo pipefail
used=$(df --output=pcent /var/lib/docker | tail -n 1 | tr -dc '0-9')
[ "${used:-0}" -ge 66 ] || exit 0
docker image prune -af --filter until=72h >/dev/null
docker builder prune -af --filter until=72h >/dev/null
docker volume prune -f >/dev/null
exit 0
