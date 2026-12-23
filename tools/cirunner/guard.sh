#!/usr/bin/env bash
# Runs on the build machine before the steps of every job
# (ACTIONS_RUNNER_HOOK_JOB_STARTED): the repository is public, and a pull
# request brings its own workflow file, which may name this machine. Only what
# was pushed to the repository itself runs here.
set -euo pipefail
if [ "${GITHUB_REPOSITORY:-}" != "$(cat /etc/pluma-ci/repository)" ]; then
	echo "refused: a job of ${GITHUB_REPOSITORY:-no repository}" >&2
	exit 1
fi
case ${GITHUB_EVENT_NAME:-} in
push | schedule | workflow_dispatch) ;;
*)
	echo "refused: ${GITHUB_EVENT_NAME:-no event} runs on the machines of GitHub only" >&2
	exit 1
	;;
esac
