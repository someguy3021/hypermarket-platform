#!/bin/bash
# Creates one database per service inside the single Postgres instance
# (db-per-service is the logical model; production would use per-service
# instances — see the repository README for the honest trade-off).
set -euo pipefail

for db in ${POSTGRES_SERVICES:-catalog}; do
  echo "creating database: $db"
  # -d postgres: the maintenance database always exists, unlike one named
  # after the superuser (default psql target).
  psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d postgres <<-EOSQL
    SELECT 'CREATE DATABASE $db'
    WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = '$db')\gexec
EOSQL
done
