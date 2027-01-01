# Stage 1: Build
FROM --platform=$BUILDPLATFORM golang:1.27 AS builder

WORKDIR /app

# Copy go.mod and go.sum first for caching
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/root/.cache/go-build go mod download
RUN go mod verify

# Version tags
ARG VERSION=dev
ARG COMMIT_SHA=unknown
ARG BUILD_TIME=unknown

# Use build args to detect target platform
ARG TARGETOS
ARG TARGETARCH

ENV CGO_ENABLED=0
ENV GOOS=$TARGETOS
ENV GOARCH=$TARGETARCH

# Copy only necessary folders
COPY cmd ./cmd
COPY internal ./internal
COPY pkg/ ./pkg

# Build main binary
RUN --mount=type=cache,target="/root/.cache/go-build" \
    go build \
    -ldflags="-X 'wealth-warden/pkg/version.Version=${VERSION}' -X 'wealth-warden/pkg/version.CommitSHA=${COMMIT_SHA}' -X 'wealth-warden/pkg/version.BuildTime=${BUILD_TIME}'" \
    -o ./server ./cmd

# Stage 2: Runtime
FROM alpine AS runtime

WORKDIR /app

RUN apk add --no-cache curl poppler-utils

# Copy only what's needed at runtime
COPY --from=builder /app/server /usr/local/bin/server

# Copy runtime assets the app reads relative to /app
COPY storage/migrations /app/storage/migrations
COPY storage/mailer-templates /app/storage/mailer-templates

RUN chmod +x /usr/local/bin/server

# The server writes to these folders. A new volume copies its owner from the folder it mounts on
RUN addgroup -g 1000 app && adduser -D -H -u 1000 -G app app \
  && mkdir logs storage/exports storage/imports storage/reports storage/scans \
  && chown app:app logs storage storage/exports storage/imports storage/reports storage/scans
USER app

ENV PATH="/usr/local/bin/server:${PATH}"

HEALTHCHECK --interval=10s --timeout=5s CMD curl --fail http://localhost:2000/health || exit 1

ENTRYPOINT ["server"]
CMD ["app"]