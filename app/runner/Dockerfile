# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/runner ./cmd/runner

# The runtime image carries the official Docker CLI. The daemon is a separate
# docker:29-dind sidecar reached over TLS; the host socket is never mounted.
FROM docker:29-cli
RUN addgroup -g 10001 -S runner \
    && adduser -u 10001 -S -D -H -G runner runner
COPY --from=build /out/runner /usr/local/bin/runner
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/runner"]
