# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/quiz ./cmd/quiz
RUN mkdir -p /out/data

FROM gcr.io/distroless/static:nonroot
WORKDIR /app
COPY --from=builder /out/quiz /app/quiz
COPY --from=builder --chown=65532:65532 /out/data /data
ENV QUIZ_ADDR=:8080 QUIZ_DATA_DIR=/data TZ=Europe/Berlin
EXPOSE 8080
VOLUME ["/data"]
USER 65532:65532
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/app/quiz", "-healthcheck"]
ENTRYPOINT ["/app/quiz"]
