test:
    go test ./...

# The server reads examples/dev directly, so YAML edits there live-reload; it
# never writes to a non-empty config dir (no editor yet). Vite proxies /api.
# Dev loop: fakeprom :9099 + server :8080 (examples/dev) + Vite :5173; Ctrl-C stops all
dev:
    #!/usr/bin/env bash
    set -euo pipefail
    tmp="$(mktemp -d)"
    cleanup() { kill $(jobs -p) 2>/dev/null || true; wait 2>/dev/null || true; rm -rf "$tmp"; }
    trap cleanup EXIT
    trap 'exit 130' INT TERM
    go build -o "$tmp/fakeprom" ./internal/devtools/fakeprom
    go build -o "$tmp/ezdash" ./cmd/ezdash
    [ -d web/node_modules ] || (cd web && npm ci)
    "$tmp/fakeprom" -addr :9099 &
    EZDASH_CONFIG_DIR="$PWD/examples/dev" EZDASH_SEED_DIR="$tmp/no-seed" EZDASH_LISTEN=:8080 "$tmp/ezdash" &
    (cd web && exec ./node_modules/.bin/vite) &
    wait
