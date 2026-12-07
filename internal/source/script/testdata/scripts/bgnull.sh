#!/bin/sh
# Leaves a background child that does not hold the output pipes.
echo $$ > "$1"
sleep 30 >/dev/null 2>&1 &
printf '%s\n' '{"version":1,"values":{"a":1}}'
