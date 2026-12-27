#!/bin/sh
# Print the licenses of everything compiled into the silicon-top binary.
#   scripts/licenses.sh > THIRD_PARTY_LICENSES
set -eu
echo "silicon-top includes the following third-party software."
section() { printf '\n%s\n%s\n\n' "================================================================================" "$1"; }
section "Go standard library and runtime"
cat "$(go env GOROOT)/LICENSE"
for os in darwin linux; do
	GOOS=$os go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/silicon-top
done | sort -u | while read -r path version dir; do
	section "$path $version"
	found=
	for f in "$dir"/LICENSE* "$dir"/LICENCE* "$dir"/COPYING* "$dir"/NOTICE*; do
		[ -f "$f" ] || continue
		cat "$f"
		found=1
	done
	[ -n "$found" ] || { echo "no license file for $path" >&2; exit 1; }
done
