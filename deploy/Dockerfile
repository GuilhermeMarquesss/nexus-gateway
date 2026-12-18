ARG DEPS=online
FROM golang:1.27.5-bookworm AS base
WORKDIR /src
COPY go.mod go.sum ./

FROM base AS online
RUN go mod download && go mod verify

FROM base AS offline
COPY vendor vendor

FROM ${DEPS} AS build
COPY cmd cmd
COPY internal internal
COPY demo demo
FROM build AS test
COPY tests tests
RUN go test -race ./...

FROM build AS binaries
RUN CGO_ENABLED=0 go build -trimpath -o /out/ ./cmd/gateway ./demo/upstream

FROM scratch
COPY --from=binaries /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=binaries /out/ /
COPY configs/compose.yaml /routes.yaml
USER 65532:65532
ENTRYPOINT ["/gateway"]
