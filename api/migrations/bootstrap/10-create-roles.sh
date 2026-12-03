#!/bin/sh
# PostgreSQL runs this before golang-migrate connects as fin_owner.
set -eu

psql --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  --set=ON_ERROR_STOP=1 --set=db_name="$POSTGRES_DB" \
  --set=owner_password="$FIN_OWNER_PASSWORD" --set=app_password="$FIN_APP_PASSWORD" <<'SQL'
BEGIN;

CREATE ROLE fin_owner LOGIN PASSWORD :'owner_password'
  NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
CREATE ROLE fin_app LOGIN PASSWORD :'app_password'
  NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;

ALTER DATABASE :"db_name" OWNER TO fin_owner;
REVOKE ALL ON DATABASE :"db_name" FROM PUBLIC;
GRANT CONNECT ON DATABASE :"db_name" TO fin_app;
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO fin_app;

COMMIT;
SQL
