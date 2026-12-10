# syntax=docker/dockerfile:1

ARG GO_VERSION=1.26.3

# Build stage
FROM golang:${GO_VERSION}-bookworm AS builder

WORKDIR /build

ENV CGO_ENABLED=0

COPY go.mod go.sum ./

RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build \
        -trimpath \
        -ldflags="-s -w" \
        -o /out/api \
        ./cmd/api


# Runtime stage
FROM debian:bookworm-slim AS runtime

RUN apt-get update && \
    apt-get install -y --no-install-recommends \
        ca-certificates \
        tzdata && \
    rm -rf /var/lib/apt/lists/*

RUN groupadd --gid 10001 nimbus && \
    useradd \
        --uid 10001 \
        --gid 10001 \
        --no-create-home \
        --shell /usr/sbin/nologin \
        nimbus

WORKDIR /app

COPY --from=builder /out/api /app/api
COPY --from=builder /build/migrations /app/migrations

USER 10001:10001

EXPOSE 8080

CMD ["/app/api"]
