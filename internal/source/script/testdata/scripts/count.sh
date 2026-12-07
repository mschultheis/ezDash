#!/bin/sh
# Appends one line to the file given as $1, then reports a value.
echo run >> "$1"
sleep 0.3
printf '%s\n' '{"version":1,"values":{"n":1}}'
