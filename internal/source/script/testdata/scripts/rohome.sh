#!/bin/sh
# Leaves a read-only directory tree in HOME; writes the HOME path to $1.
echo "$HOME" > "$1"
mkdir -p "$HOME/locked/inner"
echo x > "$HOME/locked/inner/f"
chmod 500 "$HOME/locked/inner" "$HOME/locked"
printf '%s\n' '{"version":1,"values":{"a":1}}'
