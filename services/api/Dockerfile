# syntax=docker/dockerfile:1
# Build context is the repository root: docker build -f services/api/Dockerfile .

# Override to use a registry mirror, e.g. mirror.gcr.io/library/golang:1.23-alpine.
ARG GO_IMAGE=golang:1.23-alpine

FROM ${GO_IMAGE} AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./services/api

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /usr/local/bin/api
# The committed sample dataset, so `api seed` works out of the box.
COPY testdata/intents.json /srv/testdata/intents.json
ENV ADDR=:8080 SEED_DATASET=/srv/testdata/intents.json
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/api"]
CMD ["serve"]
