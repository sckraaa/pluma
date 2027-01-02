#!/bin/sh
# Keeps the public address of the network in /run/pluma-lan/address
# (docker-compose.lan.yaml, docs/ops/lan-path.md). Without an answer the file
# stays and gets old, and bff no longer believes it.
set -eu
dir=/run/pluma-lan
while :; do
	address=$(wget -q -T 10 -O - "$URL" | head -c 64) || address=
	if printf '%s\n' "$address" | grep -qE '^[0-9]{1,3}(\.[0-9]{1,3}){3}$'; then
		# No new line: Caddy puts the file into a header as it is.
		printf '%s' "$address" >$dir/address.new
		mv $dir/address.new $dir/address
		sleep 300
	else
		echo "home-address: no address from $URL" >&2
		# The site may be starting, as in a deploy.
		sleep 15
	fi
done
