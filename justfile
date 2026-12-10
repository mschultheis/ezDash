# The server reads examples/dev directly, so YAML edits there live-reload (no
# auth is configured there, so the editor stays locked). Vite proxies /api.
# Dev loop: fakeprom :9099 + fakejson :9098 + fakezabbix :9096 + fakenetdata :9097 + fakeinflux :9095 + server :8080 (examples/dev) + Vite :5173; Ctrl-C stops all
dev:
    #!/usr/bin/env bash
    set -euo pipefail
    tmp="$(mktemp -d)"
    cleanup() { kill $(jobs -p) 2>/dev/null || true; wait 2>/dev/null || true; rm -rf "$tmp"; }
    trap cleanup EXIT
    trap 'exit 130' INT TERM
    go build -o "$tmp/fakeprom" ./internal/devtools/fakeprom
    go build -o "$tmp/fakejson" ./internal/devtools/fakejson
    go build -o "$tmp/fakezabbix" ./internal/devtools/fakezabbix
    go build -o "$tmp/fakenetdata" ./internal/devtools/fakenetdata
    go build -o "$tmp/fakeinflux" ./internal/devtools/fakeinflux
    go build -o "$tmp/fakedocker" ./internal/devtools/fakedocker
    go build -o "$tmp/ezdash" ./cmd/ezdash
    [ -d web/node_modules ] || (cd web && npm ci)
    "$tmp/fakeprom" -addr :9099 &
    "$tmp/fakejson" -addr :9098 &
    "$tmp/fakezabbix" -addr :9096 -token dev-token &
    "$tmp/fakenetdata" -addr :9097 &
    "$tmp/fakeinflux" -addr :9095 &
    "$tmp/fakedocker" -addr 127.0.0.1:9094 &
    EZDASH_SECRET_ZABBIX_TOKEN=dev-token EZDASH_DATA_DIR="$tmp/data" EZDASH_CONFIG_DIR="$PWD/examples/dev" EZDASH_SEED_DIR="$tmp/no-seed" EZDASH_LISTEN=:8080 "$tmp/ezdash" &
    (cd web && exec ./node_modules/.bin/vite) &
    wait

# Go race tests + frontend tests + type check
test:
    go test -race ./... && cd web && npm test && npm run check

# Build frontend, then the single binary (embeds web/dist)
build:
    cd web && npm ci && npm run build
    go build -ldflags "-X github.com/mschultheis/ezdash/internal/version.Version=$(git describe --tags --always --dirty 2>/dev/null)" -o ezdash ./cmd/ezdash

# Write the JSON schema files of the config to schema/
schema:
    go run ./cmd/ezdash schema -out schema

# Multi-arch image build (amd64 + arm64); not loaded into the local daemon
image:
    docker buildx build --platform linux/amd64,linux/arm64 -t ezdash:dev .

# Host-platform image, loaded into the local daemon
image-local:
    docker buildx build --load -t ezdash:dev .

# Lint the Helm chart and validate its rendered manifests
chart-lint:
    helm lint charts/ezdash --strict
    helm lint charts/ezdash --strict -f charts/ezdash/ci/full-values.yaml
    helm template t charts/ezdash | kubeconform -strict -summary
    helm template t charts/ezdash -f charts/ezdash/ci/full-values.yaml | kubeconform -strict -summary -ignore-missing-schemas
    helm lint charts/ezdash --strict -f charts/ezdash/ci/discovery-namespaced-values.yaml
    helm template t charts/ezdash -f charts/ezdash/ci/discovery-namespaced-values.yaml | kubeconform -strict -summary

# Write CHANGELOG.md for the next release (run before tagging): just changelog v0.3.0
changelog version:
    git cliff --tag {{version}} -o CHANGELOG.md
