#!/bin/sh
# Reports every environment variable as a text named after the variable.
printf '{"version":1,"texts":{'
env | grep '^[A-Za-z0-9_.-]*=' | {
	sep=''
	while IFS='=' read -r k v; do
		v=$(printf '%s' "$v" | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g')
		printf '%s"%s":"%s"' "$sep" "$k" "$v"
		sep=','
	done
}
printf '}}\n'
