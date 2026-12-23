#!/usr/bin/env bash
# clone-siblings.sh — fetch the sibling modules garnish's go.mod replaces
# beside the module, so CI builds without a committed checkout list.
#
# Usage: clone-siblings.sh <module-dir>
#
# The source of truth is go.mod: every `Replace.New.Path` starting with `../`
# names a sibling repository by its directory name. Each one is shallow-cloned
# from https://github.com/$GITHUB_REPOSITORY_OWNER/<name> at its main branch —
# no token, no secret, no pin file. Cloning is transitive: the siblings' own
# go.mod files may replace further `../` paths, so the script repeats over
# every repository it cloned until nothing new appears.
#
# Fails with the repository's name when a clone fails. glimmer gets the same
# script from its own CI Epic; the two are separate copies because each
# repository must be able to start alone.
set -euo pipefail

module_dir=$(cd "${1:?usage: clone-siblings.sh <module-dir>}" && pwd)
: "${GITHUB_REPOSITORY_OWNER:?GITHUB_REPOSITORY_OWNER must be set}"

# sibling_paths prints the `../`-prefixed replacement paths of the go.mod in
# the directory named by its argument, parsed with jq.
sibling_paths() {
  jq -r '.Replace[]? | select(.New.Path != null and (.New.Path | startswith("../"))) | .New.Path' \
    < <(cd "$1" && go mod edit -json)
}

# queue holds the module directories to scan; scanned keeps them distinct.
queue=("$module_dir")
scanned=()

while [ ${#queue[@]} -gt 0 ]; do
  dir=${queue[0]}
  queue=("${queue[@]:1}")
  scanned+=("$dir")

  for path in $(sibling_paths "$dir"); do
    name=$(basename "$path")
    target=$(dirname "$dir")/"$name"
    [ -d "$target" ] && continue

    # A failed clone must name the repository it failed on, so capture git's
    # output and report it with the repo name.
    if ! err=$(git clone --depth 1 --branch main \
      "https://github.com/$GITHUB_REPOSITORY_OWNER/$name" "$target" 2>&1); then
      echo "clone-siblings: failed to clone $name:" >&2
      echo "$err" >&2
      exit 1
    fi
    echo "clone-siblings: cloned $name beside $dir"
    queue+=("$target")
  done
done
