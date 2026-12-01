FROM node:24.22.1-alpine AS build
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
ARG VITE_API_BASE_URL=/api/v1
ENV VITE_API_BASE_URL=${VITE_API_BASE_URL}
RUN npm run build

FROM caddy:2.11.7-alpine
# Hapus file capability: pod membuang semua capability, dan binary dengan file
# capability di luar bounding set gagal start. /data dan /config milik user runtime.
RUN apk add --no-cache libcap && setcap -r /usr/bin/caddy && apk del libcap \
    && mkdir -p /data /config && chown -R 10001:10001 /data /config
COPY Caddyfile /etc/caddy/Caddyfile
COPY --from=build /src/dist /usr/share/caddy
# Port 8080 agar user non-root bisa bind. CAP_S3_PUBLIC_ORIGIN (CSP img-src) dari env container.
ENV WEB_PORT=8080
USER 10001:10001
EXPOSE 8080
