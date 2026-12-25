#!/bin/sh
# The stock nginx entrypoint runs this before exec'ing nginx as PID 1.
set -eu
size=${LOG_MAX_SIZE_MB-20}
backups=${LOG_MAX_BACKUPS-4}
days=${LOG_KEEP_DAYS-7}
for value in "$size" "$backups" "$days"; do
    case "$value" in ''|0*|*[!0-9]*) echo 'Invalid log limits' >&2; exit 1;; esac
done
[ "$size" -le 10240 ] && [ "$backups" -le 1000 ] && [ "$days" -le 3650 ] || exit 1
limit=$((size * 1048576))
cd /var/log/goseed

# Also handle a lowered limit and quiet installations with no new rotations.
prune() {
    cutoff=$(($(date +%s) - days * 86400))
    for file in access.log.[1-9]* error.log.[1-9]*; do
        [ -f "$file" ] && [ ! -L "$file" ] || continue
        n=${file#*.log.}
        case "$n" in *[!0-9]*|?????*) continue;; esac
        if [ "$n" -gt "$backups" ] || [ "$(stat -c %Y "$file")" -lt "$cutoff" ]; then
            rm -f "$file" || return 1
        fi
    done
}

rotate_file() {
    n=$backups
    while [ "$n" -ge 1 ]; do
        prev="$1.$((n - 1))"
        if [ "$n" -eq 1 ]; then prev=$1; fi
        if [ -e "$prev" ] || [ -L "$prev" ]; then
            [ -f "$prev" ] && [ ! -L "$prev" ] && [ ! -L "$1.$n" ] && [ ! -d "$1.$n" ] || return 1
            mv -f "$prev" "$1.$n" || return 1
        fi
        n=$((n - 1))
    done
}

reopen=0
rotate() {
    failed=0
    for file in access.log error.log; do
        [ -f "$file" ] && [ ! -L "$file" ] || continue
        [ "$(stat -c %s "$file")" -ge "$limit" ] || continue
        if rotate_file "$file"; then reopen=1; else failed=1; fi
    done
    if [ "$reopen" = 1 ]; then
        nginx -s reopen || return 1
        reopen=0
    fi
    return "$failed"
}

prune
if [ "${1:-}" = "--once" ]; then
    rotate
else
    (
        minutes=0
        while sleep 60; do
            rotate || echo 'Log rotation failed, retrying' >&2
            minutes=$((minutes + 1))
            if [ "$minutes" -ge 60 ]; then
                prune || echo 'Log cleanup failed, retrying next hour' >&2
                minutes=0
            fi
        done
    ) </dev/null &
fi
