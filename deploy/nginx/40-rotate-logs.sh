#!/bin/sh
# The stock nginx entrypoint runs this before exec'ing nginx as PID 1.
set -eu

rotate() {
    changed=0
    for file in /var/log/goseed/access.log /var/log/goseed/error.log; do
        [ -f "$file" ] || continue
        [ "$(stat -c %s "$file")" -ge 20971520 ] || continue
        for n in 3 2 1; do
            if [ -f "$file.$n" ]; then
                mv -f "$file.$n" "$file.$((n + 1))"
            fi
        done
        mv -f "$file" "$file.1"
        changed=1
    done
    if [ "$changed" = 1 ]; then
        nginx -s reopen
    fi
}

if [ "${1:-}" = "--once" ]; then
    rotate
else
    (while sleep 60; do rotate; done) </dev/null &
fi
