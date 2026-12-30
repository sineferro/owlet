#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# Prints the version of the source tree that it runs in, for a build to stamp into the program: the first seven characters of the
# commit, preceded by the tag if the commit has one, and followed by -dirty if a file was changed or added. An archive made by git
# has no repository, so the script reads scripts/archived.txt, which git fills in. If neither gives a version, the script fails:
# source inside another repository would otherwise get the version of that one.
set -eu
if [ ! -f go.mod ] || [ ! -f scripts/archived.txt ]; then
	echo "version.sh: not at the root of the source" >&2
	exit 1
fi
dirty=
if [ "$(git rev-parse --show-toplevel 2>/dev/null)" = "$(pwd -P)" ]; then
	commit=$(git rev-parse --verify HEAD)
	tags=$(git tag --points-at HEAD --list 'v[0-9]*' --sort=-version:refname)
	# The commit of a release may also have the tags of its rehearsals, such as v1.2.0-rc.1.
	tag=$(printf '%s\n' "$tags" | grep -v -e - | head -n 1)
	tag=${tag:-$(printf '%s\n' "$tags" | head -n 1)}
	status=$(git --no-optional-locks status --porcelain --untracked-files=normal)
	if [ -n "$status" ]; then dirty=-dirty; fi
else
	commit=$(sed -n 's/^commit \([0-9a-f]\{40\}\)$/\1/p' scripts/archived.txt)
	# Between two tags, git describes a commit as v1.2.0-3-g0123456. That tag does not belong to this commit.
	tag=$(sed -n 's/^tag \(v[0-9][0-9.]*\)$/\1/p' scripts/archived.txt)
	if [ -z "$commit" ]; then
		echo "version.sh: neither a repository nor an archive that git made" >&2
		exit 1
	fi
fi
printf '%s\n' "${tag:+$tag-}$(printf '%s' "$commit" | cut -c1-7)$dirty"
