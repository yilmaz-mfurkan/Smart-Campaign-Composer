#!/bin/sh
# Creates one database and one user for the application and one of each for the
# provider. The Postgres image runs this once, when the data volume is empty.
set -eu

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres \
  -v app_password="$APP_DB_PASSWORD" -v provider_password="$PROVIDER_DB_PASSWORD" <<'SQL'
CREATE ROLE app LOGIN PASSWORD :'app_password';
CREATE ROLE provider LOGIN PASSWORD :'provider_password';

CREATE DATABASE app OWNER app;
CREATE DATABASE provider OWNER provider;

-- By default every user may connect to every database. The owners keep access.
REVOKE CONNECT ON DATABASE app FROM PUBLIC;
REVOKE CONNECT ON DATABASE provider FROM PUBLIC;
SQL
