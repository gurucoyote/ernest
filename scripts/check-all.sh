#!/bin/sh
# Everything a change has to survive before it is called done.
#
# Staticcheck and go fix are in here because both are invisible in the plain
# build/test loop: staticcheck found dead code that had been removed from the
# wiring months earlier, and go fix lists idioms the current language no longer
# needs (ernest-28n.5, ernest-28n.3).
#
# Usage, from the repository root:
#   ./scripts/check-all.sh            # offline checks
#   ./scripts/check-all.sh --vuln     # plus govulncheck (network, slow)
#
# The binary needs a deck file for a live run, so no server is started here.
set -e
cd "$(dirname "$0")/.."

WANT_VULN=0
for arg in "$@"; do
	case "$arg" in
	--vuln) WANT_VULN=1 ;;
	*)
		echo "unknown argument $arg" >&2
		exit 2
		;;
	esac
done

# gofmt reports files instead of failing, so the emptiness is the check.
echo "== gofmt"
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	echo "unformatted files:" >&2
	echo "$unformatted" >&2
	exit 1
fi

echo "== go build ./..."
go build ./...

echo "== go vet ./..."
go vet ./...

# -race after the plain run: the SSE and room code share state, and a race
# there is invisible without it.
echo "== go test -race ./..."
go test -race -count=1 ./...

echo "== go test ./..."
go test -count=1 ./...

# The fix must be idempotent: a second pass has to print nothing.
echo "== go fix -diff ./..."
out=$(go fix -diff ./... 2>&1 || true)
case "$out" in
*fix*"is not defined"* | *"flag provided but not defined"*)
	echo "this toolchain has no go fix -diff; run it with go >= 1.26" >&2
	exit 1
	;;
*)
	if [ -n "$out" ]; then
		echo "$out" >&2
		echo "go fix reports changes; apply them in a scratch copy first" >&2
		exit 1
	fi
	;;
esac

echo "== staticcheck"
go run honnef.co/go/tools/cmd/staticcheck@latest ./...

if [ "$WANT_VULN" = "1" ]; then
	echo "== govulncheck"
	# Exit 3 is a finding, not a tool error.
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...
fi

echo "all green"
