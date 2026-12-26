#!/bin/bash
# Builds the Hugo site in the current directory as $VERSION of the docs site on
# $BRANCH, in a worktree of that branch at $SITE. $BASE_URL is the address of the
# whole site. The files of the optional directory $ROOT replace everything
# outside the version directories.

set -euo pipefail

: "${VERSION:?}" "${BASE_URL:?}" "${BRANCH:?}" "${SITE:?}"

list="$SITE/versions.json"

if [ -e "$SITE" ]; then
    git worktree remove --force "$SITE"
fi
git worktree add --force --quiet --detach "$SITE" "origin/$BRANCH"
[ -f "$list" ] || echo '[]' >"$list"

# Lists the version. Releases come last, newest first, and the newest one holds
# the latest alias. Every name becomes a directory, so it must be a plain one.
versions="$(jq --arg version "$VERSION" '
    def is_release: .version | test("^v[0-9]+(\\.[0-9]+)*$");
    def numbers: .version | ltrimstr("v") | split(".") | map(tonumber);

    if any(.version == $version) then .
    else . + [{$version, title: $version, aliases: []}] end
    | (map(select(is_release)) | sort_by(numbers) | reverse) as $releases
    | map(select(is_release | not)) + $releases
    | if $releases[0].version == $version then
        map(.aliases -= ["latest"] | if .version == $version then .aliases += ["latest"] else . end)
      else . end
    | if any(.version == "latest") then error("latest is not a version") else . end
    | (.[] | .version, .aliases[])
        |= if test("^[A-Za-z0-9][A-Za-z0-9._-]*$") then . else error("invalid name: \(.)") end
' "$list")"
echo "$versions" >"$list"

mapfile -t targets < <(jq -r --arg version "$VERSION" \
    '.[] | select(.version == $version) | .version, .aliases[]' "$list")
for name in "${targets[@]}"; do
    url="${BASE_URL%/}/$name/"
    echo "Building $VERSION for $url"
    rm -rf "${SITE:?}/$name"
    HUGO_PARAMS_VERSIONING_VERSION="$VERSION" hugo --gc --minify \
        --baseURL "$url" --destination "$SITE/$name"
done

if [ -n "${ROOT:-}" ]; then
    mapfile -t keep < <(jq -r \
        '".git", "versions.json", (.[] | .version, .aliases[]) | "!", "-name", .' "$list")
    find "$SITE" -mindepth 1 -maxdepth 1 "${keep[@]}" -exec rm -rf {} +
    cp -R "$ROOT/." "$SITE/"
fi
