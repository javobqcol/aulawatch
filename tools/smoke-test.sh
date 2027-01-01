#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Quick live smoke test for aulawatch server (:8443) and optional Windows OpenSSH workstation.
#
# Usage:
#   ./tools/smoke-test.sh --server 10.10.0.10 [--win 10.10.0.115]

set -euo pipefail

SRV=""
WIN=""
FAILS=0

while [ "$#" -gt 0 ]; do
    case "$1" in
        --server) SRV="$2"; shift 2 ;;
        --win) WIN="$2"; shift 2 ;;
        -h|--help)
            echo "Usage: $0 --server <IP> [--win <IP>]"
            exit 0
            ;;
        *) echo "Unknown option: $1" >&2; exit 1 ;;
    esac
done

[ -n "$SRV" ] || { echo "ERROR: --server <IP> is required." >&2; exit 1; }

check_tcp() {
    local label="$1" host="$2" port="$3"
    if timeout 2 bash -c "echo >/dev/tcp/${host}/${port}" 2>/dev/null; then
        printf '  \033[32mPASS\033[0m  %-28s %s:%s\n' "$label" "$host" "$port"
    else
        printf '  \033[31mFAIL\033[0m  %-28s %s:%s\n' "$label" "$host" "$port"
        FAILS=$((FAILS + 1))
    fi
}

echo "=== aulawatch Smoke Test ==="
check_tcp "Teacher Portal / API" "$SRV" 8443

HTTP_CODE="$(curl -sk -o /dev/null -w '%{http_code}' --max-time 4 "https://${SRV}:8443/" || echo 000)"
if [ "$HTTP_CODE" = "200" ]; then
    printf '  \033[32mPASS\033[0m  %-28s HTTP %s\n' "Portal HTTPS GET /" "$HTTP_CODE"
else
    printf '  \033[31mFAIL\033[0m  %-28s HTTP %s\n' "Portal HTTPS GET /" "$HTTP_CODE"
    FAILS=$((FAILS + 1))
fi

if [ -n "$WIN" ]; then
    check_tcp "Windows OpenSSH (lab)" "$WIN" 22
fi

echo "==========================="
if [ "$FAILS" -gt 0 ]; then
    printf '\033[31mFAILED: %d check(s) failed.\033[0m\n' "$FAILS"
    exit 1
fi
printf '\033[32mALL CHECKS PASSED.\033[0m\n'
