# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    export CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH; \
    go build -trimpath -ldflags="-s -w" -o /out/quiz ./cmd/quiz && \
    go build -trimpath -ldflags="-s -w" -o /out/container-init ./cmd/container-init
RUN mkdir -m 0700 /out/appdata

FROM gcr.io/distroless/static:nonroot
WORKDIR /app
COPY --from=builder /out/quiz /app/quiz
COPY --from=builder /out/container-init /container-init
COPY --from=builder --chown=65532:65532 /out/appdata /appdata
ENV QUIZ_ADDR=:8080 QUIZ_DATA_DIR=/appdata TZ=Europe/Berlin \
    TMPDIR=/appdata SQLITE_TMPDIR=/appdata \
    QUIZ_TRUSTED_PROXIES=loopback,private QUIZ_CLIENT_IP_HEADER=CF-Connecting-IP
EXPOSE 8080
VOLUME ["/appdata"]
USER 0:0
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/container-init", "-healthcheck"]
ENTRYPOINT ["/container-init"]
