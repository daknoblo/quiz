# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=dev
ARG CHANNEL=local
ARG COMMIT=
ARG DATE=
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    export CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH; \
    go build -trimpath -ldflags="-s -w -X github.com/daknoblo/quiz/internal/buildinfo.Version=${VERSION} -X github.com/daknoblo/quiz/internal/buildinfo.Channel=${CHANNEL} -X github.com/daknoblo/quiz/internal/buildinfo.Commit=${COMMIT} -X github.com/daknoblo/quiz/internal/buildinfo.Date=${DATE}" -o /out/quiz ./cmd/quiz && \
    go build -trimpath -ldflags="-s -w" -o /out/container-init ./cmd/container-init
RUN mkdir -m 0700 /out/appdata

FROM gcr.io/distroless/static:nonroot
LABEL org.opencontainers.image.title="quiz" \
      org.opencontainers.image.description="Moderiertes Bilderrätsel fürs Team: alte Fotos erkennen, gemeinsam tippen, Rangliste feiern." \
      org.opencontainers.image.source="https://github.com/daknoblo/quiz" \
      org.opencontainers.image.documentation="https://github.com/daknoblo/quiz/tree/main/docs"
WORKDIR /app
COPY --from=builder /out/quiz /app/quiz
COPY --from=builder /out/container-init /container-init
COPY LICENSE THIRD_PARTY_NOTICES.md /licenses/
COPY --from=builder --chown=65532:65532 /out/appdata /appdata
ENV QUIZ_ADDR=:8080 QUIZ_DATA_DIR=/appdata TZ=Europe/Berlin \
    TMPDIR=/appdata SQLITE_TMPDIR=/appdata \
    QUIZ_TRUSTED_PROXIES=loopback,private QUIZ_CLIENT_IP_HEADER=CF-Connecting-IP
EXPOSE 8080
VOLUME ["/appdata"]
USER 0:0
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/container-init", "-healthcheck"]
ENTRYPOINT ["/container-init"]
