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
#
# The worker runs as root only so it can start each strategy as a dedicated
# uid (SANDBOX_UID_BASE + slot). The harness copy, the Go caches and the
# strategy cache are root-owned, so a strategy cannot alter the code that
# scores other tenants' runs. docker-compose.yml drops every capability
# except the few this needs.
FROM ${GO_IMAGE}
RUN apk add --no-cache git ca-certificates
COPY --from=build /out/worker /usr/local/bin/worker
COPY --from=build /src /srv/harness
ENV HOME=/root \
    GOPATH=/root/go \
    GOCACHE=/root/.cache/go-build \
    HARNESS_SRC=/srv/harness \
    BUILD_CACHE_DIR=/var/cache/route-replay/strategies \
    SANDBOX_UID_BASE=61000 \
    GOTOOLCHAIN=local
# Warm the module and build caches so the first submission builds offline and fast.
RUN cd /srv/harness && go mod download && go build ./pkg/routereplay ./services/worker/protocol \
 && chmod -R go-w /srv/harness && chmod 0700 /root
WORKDIR /root
ENTRYPOINT ["/usr/local/bin/worker"]
