# syntax=docker/dockerfile:1

FROM node:24.24.0-alpine3.25 AS build
WORKDIR /web
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

# This image runs without root and listens on port 8080.
FROM nginxinc/nginx-unprivileged:1.30.6-alpine3.24-slim
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /web/dist /usr/share/nginx/html
# The default signal waits for open connections, and an event stream never ends.
STOPSIGNAL SIGTERM
