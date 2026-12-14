#!/bin/sh
# Prints the GOFLAGS for a build of cmd/tuios as it ships: the GOFLAGS go
# already has (the environment or go env -w), then -gcflags=PATTERN=-l for
# each package in scripts/noinline-packages.txt. Use it as
#
#   GOFLAGS="$(scripts/goflags.sh)" go build ./cmd/tuios
#
# Set GOFLAGS on the go build command only: in GOFLAGS the -gcflags also
# reach go test and go vet.
set -eu
list="$(cd "$(dirname "$0")" && pwd)/noinline-packages.txt"
flags=$(go env GOFLAGS)
while IFS= read -r line || [ -n "$line" ]; do
	line=${line%%#*}
	# The first field of the line, without globbing the pattern.
	read -r pkg _ <<EOF
$line
EOF
	[ -n "$pkg" ] || continue
	flags="$flags -gcflags=$pkg=-l"
done <"$list"
printf '%s\n' "${flags# }"
