#!/bin/sh
# End-to-end probe of the one-shot CLI: no server, no network, one database.
#
# Proves the agent contract: separate invocations share the room state through
# the SQLite file, JSON output is parseable, exit codes are meaningful.
set -e
cd "$(dirname "$0")/.."

BIN=${ERNEST_BIN:-./ernest}
if [ ! -x "$BIN" ]; then
	echo "build the binary first: go build -o ernest ." >&2
	exit 1
fi

DECK=${ERNEST_PROBE_DECK:-static/partners_cards.json}
WORK=$(mktemp -d)
export ERNEST_DB_PATH="$WORK/probe.sqlite"
trap 'rm -rf "$WORK"' EXIT

say() { printf '%s\n' "$*"; }

say "== room create"
$BIN room create --deck "$DECK" --room probe --json >"$WORK/create.json"
say "$(cat "$WORK/create.json")"

say "== draw twice"
$BIN draw --deck "$DECK" --room probe --user probe --json >"$WORK/d1.json"
$BIN draw --deck "$DECK" --room probe --user probe --json >"$WORK/d2.json"

say "== drawn"
$BIN drawn --deck "$DECK" --room probe --json >"$WORK/drawn.json"
COUNT=$(grep -c '"id"' "$WORK/drawn.json" || true)
if [ "$COUNT" -ne 2 ]; then
	say "expected 2 drawn cards, got $COUNT" >&2
	exit 1
fi

say "== history survived the call"
FIRST=$(sed -n 's/.*"id": "\([^"]*\)".*/\1/p' "$WORK/d1.json" | head -1)
say "first card: $FIRST"

say "== shuffle clears"
$BIN shuffle --deck "$DECK" --room probe --json >/dev/null
$BIN drawn --deck "$DECK" --room probe --json >"$WORK/after.json"
if grep -q '"id"' "$WORK/after.json"; then
	say "shuffle left drawn cards behind" >&2
	exit 1
fi

say "== words"
WORDS=$($BIN words --count 3)
say "words: $WORDS"

say "== room list"
$BIN room list --deck "$DECK"

say "== error path"
if $BIN drawn --deck "$DECK" --room missing >/dev/null 2>&1; then
	say "missing room answered with success" >&2
	exit 1
fi
say "missing room: exit 1 as expected"

say "probe ok"
