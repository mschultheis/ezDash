#!/bin/sh
# Leaves a background child that keeps stdout open after the script exits.
echo $$ > "$1"
sleep 30 &
printf '%s\n' '{"version":1,"values":{"a":1}}'
