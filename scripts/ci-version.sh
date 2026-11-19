#!/usr/bin/env bash
# Work out the image version for a CI pipeline and write it as a dotenv file
# (VERSION=..., RELEASE=true|false) for the following jobs.
#
#   release  Next version from the conventional commits since the latest tag
#            (`cog bump --auto --dry-run`), or 1.0.0 if there is no tag yet.
#            No VERSION and RELEASE=false when no commit warrants a bump
#            (only docs:, chore:, ...).
#   pre      Current version plus a pre-release suffix:
#            <current>-<branch slug>.<build id>, e.g. 1.3.1-new-header.4711
#            (current is 1.0.0 before the first release).
#            Note that in semver this sorts *before* <current>.
#
# Usage: scripts/ci-version.sh release|pre <out.env>
# "pre" mode reads REF_SLUG and BUILD_ID from the environment.
set -euo pipefail

mode="${1:?usage: ci-version.sh release|pre <out.env>}"
out="${2:?usage: ci-version.sh release|pre <out.env>}"
semver='^v?([0-9]+\.[0-9]+\.[0-9]+)$'
initial=1.0.0

case "$mode" in
  release)
    # No release tag yet: the first release is 1.0.0. cog has no setting for
    # an initial version (it would start from 0.0.0), so handle it here.
    if ! cog get-version >/dev/null 2>&1; then
      echo "No release tag yet; first release is ${initial}."
      echo "VERSION=${initial}" > "$out"
      echo "RELEASE=true" >> "$out"
      cat "$out"
      exit 0
    fi
    # stdout is the next tag (e.g. v0.3.0), or a "nothing to bump" notice.
    # --skip-untracked: CI leaves caches and this dotenv file in the checkout.
    # A real cog error (exit != 0) fails the job via set -e.
    next="$(cog bump --auto --dry-run --skip-untracked)"
    next="$(tail -n 1 <<< "$next")"
    if [[ "$next" =~ $semver ]]; then
      echo "VERSION=${BASH_REMATCH[1]}" > "$out"
      echo "RELEASE=true" >> "$out"
    else
      echo "No feat/fix/breaking commit since the last tag; nothing to release."
      # No VERSION line: the build-image and release jobs skip when it is unset.
      echo "RELEASE=false" > "$out"
    fi
    ;;
  pre)
    current="$(cog get-version --fallback "$initial" 2>/dev/null)"
    # REF_SLUG must be lowercase [a-z0-9-], at most 63 chars: valid both as a
    # semver pre-release identifier and in an OCI tag (max 128 chars).
    slug="${REF_SLUG:?}"
    slug="${slug##-}"; slug="${slug%%-}"
    echo "VERSION=${current}-${slug}.${BUILD_ID:?}" > "$out"
    echo "RELEASE=false" >> "$out"
    ;;
  *)
    echo "unknown mode: $mode" >&2
    exit 2
    ;;
esac

cat "$out"
