# syntax=docker/dockerfile:1

# Stage 1: frontend (runs on the build host; output is architecture independent)
FROM --platform=$BUILDPLATFORM node:26-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stage 2: Go binary, cross-compiled natively (no QEMU)
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/ezdash ./cmd/ezdash
# Empty config dir owned by nonroot so a fresh volume is writable.
RUN mkdir -p /out/config

# Stage 3: runtime
FROM gcr.io/distroless/static:nonroot
LABEL org.opencontainers.image.title="ezDash" \
      org.opencontainers.image.description="Homelab dashboard with live tiles from Prometheus/VictoriaMetrics and health checks" \
      org.opencontainers.image.source="https://github.com/mschultheis/ezdash"
COPY --from=build /out/ezdash /ezdash
COPY --from=build --chown=65532:65532 /out/config /config
USER nonroot
VOLUME /config
EXPOSE 8080
ENTRYPOINT ["/ezdash"]
