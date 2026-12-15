#!/usr/bin/env bash
# Decides the release channel and the version of a workflow run and prints
# channel=… and version=… for $GITHUB_OUTPUT.
#   main              -> stable channel, version stable-<UTC timestamp>, image :latest
#   develop           -> dev channel,    version dev-<UTC timestamp>,    image :dev
#   tag vX.Y.Z on main -> stable channel, version X.Y.Z,                 image :X.Y.Z and :X.Y
#   pull request      -> candidate build only, nothing is published
set -euo pipefail

stamp=$(date -u +%Y%m%d-%H%M)
case "${GITHUB_EVENT_NAME:-}:${GITHUB_REF_TYPE:-}:${GITHUB_REF_NAME:-}" in
  pull_request:*)
    channel=candidate
    version="pr-${GITHUB_REF_NAME%%/*}"
    ;;
  *:branch:main)
    channel=stable
    version="stable-${stamp}"
    ;;
  *:branch:develop)
    channel=dev
    version="dev-${stamp}"
    ;;
  *:tag:*)
    version="${GITHUB_REF_NAME#v}"
    if ! [[ "$GITHUB_REF_NAME" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
      echo "::error::Only vX.Y.Z version tags are publishable." >&2
      exit 1
    fi
    if ! git merge-base --is-ancestor HEAD refs/remotes/origin/main; then
      echo "::error::Version tags must point to a commit on main." >&2
      exit 1
    fi
    channel=stable
    ;;
  *)
    echo "::error::Only pull requests, main, develop and vX.Y.Z tags may build." >&2
    exit 1
    ;;
esac

printf 'channel=%s\nversion=%s\n' "$channel" "$version"
