#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
umask 077
mkdir -p .local/plugins
if [ ! -s .local/db-password ]; then openssl rand -hex 24 > .local/db-password; fi
if docker container inspect waypay-dedicated-core-pg17 >/dev/null 2>&1; then
 docker start waypay-dedicated-core-pg17 >/dev/null
else
 POSTGRES_PASSWORD="$(cat .local/db-password)" docker run -d --name waypay-dedicated-core-pg17 -e POSTGRES_PASSWORD -e POSTGRES_DB=waypay_demo -p 127.0.0.1:55497:5432 -v waypay-dedicated-core-data:/var/lib/postgresql/data postgres:17-alpine -c timezone=Europe/Moscow
fi
if [ ! -d web/node_modules ]; then npm ci --prefix web --no-audit --no-fund; fi
npm run build --prefix web
go build -tags demo -o .local/waypay-demo ./cmd/server
exec .local/waypay-demo
