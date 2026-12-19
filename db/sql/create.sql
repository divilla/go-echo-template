-- Run with psql against the postgres maintenance database:
--   psql "postgres://postgres:postgres@localhost:5432/postgres" -f db/sql/create.sql
-- Optionally override the database name:
--   psql "postgres://postgres:postgres@localhost:5432/postgres" -v dbname=todos -f db/sql/create.sql

\if :{?dbname}
\else
  \set dbname todos
\endif

SELECT format('CREATE DATABASE %I', :'dbname')
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = :'dbname')\gexec
