-- Seeds demo data:
--   psql "postgres://postgres:postgres@localhost:5432/todos" -f db/sql/seed.sql
--   Note: migrations must be run before seeding (`make db-migrate-up && make db-seed`).

INSERT INTO todo (title, description, completed)
SELECT v.title, v.description, v.completed
FROM (VALUES
    ('Set up Go Echo server', 'Initialize project layout and config', true),
    ('Connect to PostgreSQL', 'Verify pgxpool connection to todos database', false),
    ('Build CRUD endpoints', 'Add handlers for listing, creating, updating, and deleting todos', false)
) AS v(title, description, completed)
WHERE NOT EXISTS (SELECT 1 FROM todo);
