# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

ARG TARGETOS
ARG TARGETARCH

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" \
    go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM scratch

WORKDIR /app

COPY --from=builder --chown=65532:65532 /out/server ./server
COPY --from=builder --chown=65532:65532 /src/gen/openapi/blog/v1/blog.swagger.json ./gen/openapi/blog/v1/blog.swagger.json

USER 65532:65532

EXPOSE 8080 50051

ENTRYPOINT ["./server"]
