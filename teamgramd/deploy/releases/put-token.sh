#!/usr/bin/env bash
# Makes the upload token of the releases service on the server, if there is
# none, and sets it as the secret RELEASES_UPLOAD_TOKEN of the environment
# "release" of each client repository, which CI uploads builds with
# (docs/ops/releases.md). The token is never printed or passed on a command
# line.
#
# The ssh user is root or a user with passwordless sudo: the directory is
# root's, so for any other user the remote commands run under sudo -n, which
# fails instead of waiting for a password.
#
#   put-token.sh <ssh host> [<owner/repo> ...]
set -euo pipefail
[ $# -ge 1 ] || { echo "usage: $0 <ssh host> [<owner/repo> ...]" >&2; exit 2; }
host=$1
shift
repos=("$@")
[ ${#repos[@]} -gt 0 ] || repos=(sckraaa/pluma-android sckraaa/pluma-ios sckraaa/pluma-desktop sckraaa/pluma-macos)
DIR=${PLUMA_RELEASES_SECRETS:-/opt/pluma/releases}
if [[ "$DIR" != /* || "$DIR" == *"'"* ]]; then
	echo "put-token: PLUMA_RELEASES_SECRETS must be an absolute path without quotes" >&2
	exit 2
fi

# as_root runs the script on its stdin as root on the host. The script, not
# the command line, carries the paths.
as_root() {
	# $(id -u) is the host's, not expanded here.
	# shellcheck disable=SC2016
	ssh "$host" 'if [ "$(id -u)" = 0 ]; then exec sh -s; else exec sudo -n sh -s; fi'
}

as_root <<EOF
set -e
install -d -m 0700 '$DIR'
if [ ! -s '$DIR/upload-token' ]; then
	umask 077
	openssl rand -hex 32 > '$DIR/upload-token.tmp'
	chmod 0400 '$DIR/upload-token.tmp'
	mv -f '$DIR/upload-token.tmp' '$DIR/upload-token'
fi
EOF
# Read once and checked before any repository gets it: a read that failed
# (a sudo that wants a password) must not set an empty secret.
token=$(as_root <<<"cat '$DIR/upload-token'")
if [[ ! "$token" =~ ^[0-9a-f]{64}$ ]]; then
	echo "put-token: $host:$DIR/upload-token is not 64 hex digits; no secret was set" >&2
	exit 1
fi
for repo in "${repos[@]}"; do
	printf '%s' "$token" | gh secret set RELEASES_UPLOAD_TOKEN --env release -R "$repo"
	echo "put-token: RELEASES_UPLOAD_TOKEN set in $repo (release)"
done
