# The built site, served with the API behind the same address. Used on a server (docs/SERVER.md);
# a development machine runs Vite instead.
FROM node:22-bookworm-slim AS build
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM caddy:2-alpine
COPY Caddyfile /etc/caddy/Caddyfile
COPY --from=build /src/build /srv
EXPOSE 8080
