# syntax=docker/dockerfile:1

# Stage 1: frontend (runs on the build host; output is architecture independent)
FROM --platform=$BUILDPLATFORM node:26-alpine@sha256:86e5f875d14818ce8131f24a3e8936c20694140045b8f03b645e60534852424e AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stage 2: Go binary, cross-compiled natively (no QEMU)
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:cf2fc05a29c7c40e7e14c6528ed5ca016d2b82daa1104c8004d9679589c7ed4d AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=""
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath \
      -ldflags="-s -w -X github.com/mschultheis/ezdash/internal/version.Version=${VERSION}" \
      -o /out/ezdash ./cmd/ezdash
# Empty config dir owned by nonroot so a fresh volume is writable.
RUN mkdir -p /out/config

# Stage 3: runtime (Alpine for sh, curl and jq in scripts; tini reaps script children)
FROM alpine:3.25.0@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc
LABEL org.opencontainers.image.title="ezDash" \
      org.opencontainers.image.description="Homelab dashboard with live tiles from Prometheus/VictoriaMetrics, HTTP/JSON APIs and scripts, and health checks" \
      org.opencontainers.image.source="https://github.com/mschultheis/ezDash" \
      org.opencontainers.image.licenses="Apache-2.0"
RUN apk add --no-cache tini curl jq \
 && addgroup -g 65532 -S nonroot \
 && adduser -u 65532 -S -G nonroot -H nonroot
COPY --from=build /out/ezdash /ezdash
COPY --from=build --chown=65532:65532 /out/config /config
USER 65532:65532
VOLUME /config
EXPOSE 8080
ENTRYPOINT ["/sbin/tini","--","/ezdash"]
