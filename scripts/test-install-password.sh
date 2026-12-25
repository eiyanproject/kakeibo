#!/usr/bin/env bash
# Checks install.sh's DB password logic without installing anything:
# random (48 hex chars, different each time) when unset, honoured when set,
# and the old default is gone. Run: bash scripts/test-install-password.sh
set -euo pipefail
f="$(dirname "$0")/install.sh"
line="$(grep '^DB_PASS=' "$f")"
fail() { echo "FAIL: $*" >&2; exit 1; }
a="$(unset KAKEIBO_DB_PASSWORD; eval "$line"; printf %s "$DB_PASS")"
b="$(unset KAKEIBO_DB_PASSWORD; eval "$line"; printf %s "$DB_PASS")"
[[ "$a" =~ ^[0-9a-f]{48}$ ]] || fail "generated password is not 48 hex characters"
[[ "$a" != "$b" ]] || fail "two runs gave the same password"
[[ "$a" != kakeibo ]] || fail "default password still in use"
c="$(KAKEIBO_DB_PASSWORD=chosen; eval "$line"; printf %s "$DB_PASS")"
[[ "$c" == chosen ]] || fail "KAKEIBO_DB_PASSWORD was not honoured"
grep -q 'umask 077' "$f" || fail ".env is not written with mode 600"
echo "ok"
