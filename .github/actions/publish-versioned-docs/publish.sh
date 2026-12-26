#!/bin/bash
# Commits the built docs in $SITE, a worktree of the site branch, and pushes
# them to $BRANCH.

set -euo pipefail

: "${SITE:?}" "${VERSION:?}" "${BRANCH:?}" "${TOKEN:?}"

source="$(git rev-parse --short=7 HEAD)"
cd "$SITE"

git add --all
if git diff --cached --quiet; then
    echo "The build of $VERSION changed nothing on $BRANCH."
    exit 0
fi

git -c user.name='github-actions[bot]' \
    -c user.email='41898282+github-actions[bot]@users.noreply.github.com' \
    commit --quiet -m "docs: publish $VERSION from $source"

# The helper reads the token from the environment, which keeps it off the
# command line.
# shellcheck disable=SC2016
git -c credential.helper= \
    -c credential.helper='!f() { echo username=x-access-token; echo "password=$TOKEN"; }; f' \
    push --quiet origin "HEAD:refs/heads/$BRANCH"
echo "Published $VERSION to $BRANCH."
