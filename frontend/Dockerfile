# The built site, served with the API behind the same address. Used on a server (docs/SERVER.md);
# a development machine runs Vite instead. Built from the root of the repository: the site gives the connector to
# download, which is made of scripts/.
FROM node:22-bookworm-slim AS build
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY scripts/*.py /src/scripts/
COPY frontend .
RUN npm run build

FROM caddy:2-alpine
COPY frontend/Caddyfile /etc/caddy/Caddyfile
COPY --from=build /src/frontend/build /srv
EXPOSE 8080
