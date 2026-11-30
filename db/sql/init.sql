-- Run with psql against the postgres maintenance database:
--   psql "postgres://postgres:postgres@localhost:5432/postgres" -f db/init.sql

SELECT 'CREATE DATABASE todos'
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'todos')\gexec

\c todos

CREATE TABLE IF NOT EXISTS todo (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    title       TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    completed   BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO todo (title, description, completed)
SELECT v.title, v.description, v.completed
FROM (VALUES
    ('Set up Go Echo server', 'Initialize project layout and config', true),
    ('Connect to PostgreSQL', 'Verify pgxpool connection to todos database', false),
    ('Build CRUD endpoints', 'Add handlers for listing, creating, updating, and deleting todos', false)
) AS v(title, description, completed)
WHERE NOT EXISTS (SELECT 1 FROM todo);
