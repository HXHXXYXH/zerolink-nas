# syntax=docker/dockerfile:1

ARG GO_VERSION=1.27
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS builder

ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=dev
ARG COMMIT=unknown

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
COPY web ./web

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath \
    -ldflags="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
    -o /out/zerolink ./cmd/zerolink

FROM alpine:3.21

LABEL org.opencontainers.image.title="ZeroLink-NAS" \
      org.opencontainers.image.description="Zero-extra-storage Hard Link & Kernel Read-Only Bind Mount Web UI for QNAP QTS and Linux NAS" \
      org.opencontainers.image.source="https://github.com/HXHXXYXH/zerolink-nas" \
      org.opencontainers.image.licenses="AGPL-3.0-only"

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app
COPY --from=builder /out/zerolink /usr/local/bin/zerolink
COPY configs/config.docker.example.json /app/config.docker.example.json
COPY configs/mounts.conf.example /app/mounts.conf.example

ENV ZEROLINK_CONFIG=/data/config.json \
    TZ=Asia/Shanghai

VOLUME ["/data"]
EXPOSE 8780

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8780/api/health >/dev/null 2>&1 || exit 1

ENTRYPOINT ["/usr/local/bin/zerolink"]
CMD ["serve"]
