#!/bin/sh
printf '{"version":1,"status":"error","message":"login with %s failed","texts":{"t":"tok=%s"}}\n' "$TOKEN" "$TOKEN"
echo "stderr also has $TOKEN" >&2
