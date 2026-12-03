#!/bin/sh
set -eu

psql -X -v ON_ERROR_STOP=1 -U "${POSTGRES_USER:-postgres}" -d "$POSTGRES_DB" \
  -c 'SELECT version, dirty FROM public.schema_migrations;'
