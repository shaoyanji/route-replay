# syntax=docker/dockerfile:1
# Build context is the repository root: docker build -f services/worker/Dockerfile .

# Override to use a registry mirror, e.g. mirror.gcr.io/library/golang:1.23-alpine.
ARG GO_IMAGE=golang:1.23-alpine

FROM ${GO_IMAGE} AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/worker ./services/worker

# The runtime keeps the Go toolchain and a copy of the harness module: the
# worker compiles submitted strategies against it, offline (GOPROXY=off).
FROM ${GO_IMAGE}
RUN apk add --no-cache git ca-certificates \
 && adduser -D -u 10001 worker
COPY --from=build /out/worker /usr/local/bin/worker
COPY --from=build --chown=worker:worker /src /srv/harness
USER worker
ENV HOME=/home/worker \
    GOPATH=/home/worker/go \
    GOCACHE=/home/worker/.cache/go-build \
    HARNESS_SRC=/srv/harness \
    BUILD_CACHE_DIR=/home/worker/.cache/strategies \
    GOTOOLCHAIN=local
# Warm the module and build caches so the first submission builds offline and fast.
RUN cd /srv/harness && go mod download && go build ./pkg/routereplay ./services/worker/protocol
WORKDIR /home/worker
ENTRYPOINT ["/usr/local/bin/worker"]
