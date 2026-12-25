FROM --platform=$BUILDPLATFORM node:24.19.0-bookworm-slim AS build
WORKDIR /src
RUN npm install --global pnpm@11.15.1
COPY web/admin/package.json web/admin/pnpm-lock.yaml web/admin/pnpm-workspace.yaml ./
RUN --mount=type=cache,id=goseed-pnpm,target=/pnpm/store \
    pnpm install --frozen-lockfile --store-dir=/pnpm/store
COPY web/admin/ ./
ARG ADMIN_WEB_PATH=/admin
ARG VITE_PROJECT_NAME
ARG VITE_BUILD_REVISION=local
RUN pnpm build

FROM scratch AS dist
COPY --from=build /src/dist/ /

FROM nginx:1.28.0-alpine AS server
ENV TZ=Asia/Shanghai
RUN apk add --no-cache tzdata
ENV NGINX_ENVSUBST_FILTER=^ADMIN_WEB_PREFIX$
COPY --chmod=755 deploy/nginx/15-admin-path.envsh /docker-entrypoint.d/15-admin-path.envsh
COPY deploy/nginx/admin-web.conf /etc/nginx/templates/default.conf.template
