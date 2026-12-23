FROM nginx:1.28.0-alpine
ENV TZ=Asia/Shanghai
RUN apk add --no-cache tzdata
COPY --chmod=755 deploy/nginx/40-rotate-logs.sh /docker-entrypoint.d/40-rotate-logs.sh
COPY deploy/nginx/default.conf /etc/nginx/conf.d/default.conf
