# syntax=docker/dockerfile:1.19
FROM --platform=$BUILDPLATFORM golang:1.25.11-bookworm AS base
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
ARG TARGETOS
ARG TARGETARCH
ENV CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH
COPY pkg/timezone ./pkg/timezone
COPY cmd/probe/main.go cmd/probe/http_only.go ./cmd/probe/
RUN --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -tags=http_probe -o /out/probe ./cmd/probe && mkdir -p /data/files
COPY pkg ./pkg
ARG SERVICE_PATH

FROM base AS task-build
# Include each domain's job adapters, private dependencies and embedded resources.
# Changes to HTTP/RPC entry points or the other task process must not invalidate this layer.
COPY --exclude=*/rpc --exclude=*/cmd --exclude=worker --exclude=scheduler services/ ./services/
COPY ${SERVICE_PATH} ./${SERVICE_PATH}
RUN --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -o /out/bin/server "./${SERVICE_PATH}"

FROM base AS backend-build
COPY apps ./apps
COPY services ./services
COPY cmd/probe/rpc.go ./cmd/probe/
RUN --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -o /out/bin/server "./${SERVICE_PATH}" && \
    case "$SERVICE_PATH" in \
        services/*/rpc) go build -trimpath -o /out/probe ./cmd/probe ;; \
    esac && \
    case "$SERVICE_PATH" in \
        services/system/rpc) go build -trimpath -o /out/bin/systemctl ./services/system/cmd/system ;; \
        services/member/rpc) go build -trimpath -o /out/bin/memberctl ./services/member/cmd/member ;; \
    esac

FROM gcr.io/distroless/static-debian13:nonroot@sha256:18f4cc26c9ffa7f20a359298be7deadac5c607c8e03a02b8119f1a5fc2f82c99 AS runtime
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=base --chown=65532:65532 /data/ /app/data/
ARG SERVICE_PATH
COPY ${SERVICE_PATH}/etc /app/${SERVICE_PATH}/etc
USER 65532:65532
ENTRYPOINT ["/app/server"]

FROM runtime AS task
COPY --from=task-build /out/probe /app/
COPY --from=task-build /out/bin/ /app/

FROM runtime AS backend
COPY --from=backend-build /out/probe /app/
COPY --from=backend-build /out/bin/ /app/
