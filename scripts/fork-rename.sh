#!/bin/sh
# fork-rename.sh: give this tree the fork's module path.
#
# Usage: scripts/fork-rename.sh [PATH]
#
# The tuios branches of Gaurav-Gosain/mygo are an upstream release tag, the
# patch/* branches on top, and a commit made by this script. To move to a new
# upstream tag, apply the patch branches on it and run this script again, then
# commit what it changed.
#
# It rewrites every Go import path, linker -X name and command that names the
# module to PATH (default github.com/Gaurav-Gosain/mygo), in every text file
# the repository tracks. It reads both the upstream path (github.com/egoist/mygo)
# and the fork path without a major version suffix, so a tree that already has
# the fork path can move to a new one, such as github.com/Gaurav-Gosain/mygo/v2.
# URLs (https://github.com/egoist/mygo/...) stay as they are: the release assets
# they point at, such as libghostty-vt and SQLite, live upstream. npm package
# names (@egoist/mygo-*) stay too. benchmarks/dashboard/mygo-old stays: it
# pins an old upstream release to compare against.
set -eu
cd "$(git rev-parse --show-toplevel)"
to=${1:-github.com/Gaurav-Gosain/mygo}
for from in github.com/egoist/mygo github.com/Gaurav-Gosain/mygo; do
	[ "$from" = "$to" ] && continue
	git grep -l -I -z "$from" -- . ':!scripts/fork-rename.sh' ':!benchmarks/dashboard/mygo-old' |
		xargs -0 -r perl -pi -e "s{(?<!://)\\Q$from\\E(?![\\w-]|/v[0-9]+(?![\\w-]))}{$to}g"
done
# Imports sort by path, and the new path sorts elsewhere in its group.
git diff --name-only -z -- '*.go' | xargs -0 -r gofmt -w
echo "renamed: $(git diff --name-only | wc -l) files"
