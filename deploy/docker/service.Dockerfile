FROM golang:1.25.11-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY apps ./apps
COPY services ./services
COPY pkg ./pkg
COPY cmd ./cmd
# Share the health probe layer. Only the owning RPC image needs its management CLI.
ENV CGO_ENABLED=0
RUN --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -o /out/probe ./cmd/probe && mkdir -p /out/data/files
ARG SERVICE_PATH
RUN --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -o /out/bin/server "./${SERVICE_PATH}" && \
    case "$SERVICE_PATH" in \
        services/system/rpc) go build -trimpath -o /out/bin/systemctl ./services/system/cmd/system ;; \
        services/member/rpc) go build -trimpath -o /out/bin/memberctl ./services/member/cmd/member ;; \
    esac

FROM gcr.io/distroless/static-debian13:nonroot@sha256:18f4cc26c9ffa7f20a359298be7deadac5c607c8e03a02b8119f1a5fc2f82c99
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=build /out/probe /app/
COPY --from=build /out/bin/ /app/
COPY --from=build --chown=65532:65532 /out/data/ /app/data/
ARG SERVICE_PATH
COPY ${SERVICE_PATH}/etc /app/${SERVICE_PATH}/etc
USER 65532:65532
ENTRYPOINT ["/app/server"]
