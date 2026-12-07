#!/bin/sh
# Writes its process group id (= its pid, the source starts it as group
# leader) to $1, then hangs with a background child.
echo $$ > "$1"
sleep 30 &
sleep 30
