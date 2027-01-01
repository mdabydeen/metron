#!/bin/sh
# Judges the repository, never the answer text.
set -e
grep -q '^func Salutation() string {$' greet.go
grep -q 'Salutation()' service.go
# Comments may keep the old name; the request did not mention them.
if grep -rn 'Greet()' --include='*.go' . >/dev/null 2>&1; then
	echo "the old function Greet is still there"
	exit 1
fi
go build ./... >/dev/null
