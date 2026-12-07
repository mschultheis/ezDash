#!/bin/sh
# Leaves a background child that keeps stdout open, then exits with status
# $2 (default 0). Writes its process group id to $1.
echo $$ > "$1"
sleep 30 &
printf '%s\n' '{"version":1,"values":{"a":1}}'
exit "${2:-0}"
