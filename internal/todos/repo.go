package todos

import (
	"context"
	"errors"

	"github.com/divilla/go-echo-template/internal/models"
	"github.com/divilla/go-echo-template/pkg/errs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const todoColumns = "id, title, description, completed, created_at, updated_at"

// Repo handles persistence for todos using pgxpool.
type Repo struct {
	pool *pgxpool.Pool
}

// NewRepo creates a new todo repository.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

// List returns all todos ordered by id.
func (r *Repo) List(ctx context.Context) ([]models.Todo, error) {
	rows, err := r.pool.Query(ctx, `
		select `+todoColumns+`
		from todo
		order by id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]models.Todo, 0)

	for rows.Next() {
		item, err := scanTodo(rows)
		if err != nil {
			return nil, err
		}

		items = append(items, item)
	}

	return items, rows.Err()
}

// Get returns a single todo by id.
func (r *Repo) Get(ctx context.Context, id int64) (models.Todo, error) {
	item, err := scanTodo(r.pool.QueryRow(ctx, `
		select `+todoColumns+`
		from todo
		where id = $1
	`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Todo{}, errs.ErrNotFound
	}

	return item, err
}

// Create inserts a new todo and returns the created record.
func (r *Repo) Create(ctx context.Context, req *models.TodoCreateRequest) (models.Todo, error) {
	return scanTodo(r.pool.QueryRow(ctx, `
		insert into todo (title, description, completed)
		values ($1, $2, $3)
		returning `+todoColumns+`
	`, req.Title, req.Description, req.Completed))
}

// Update modifies an existing todo and returns the updated record.
func (r *Repo) Update(ctx context.Context, req *models.TodoUpdateRequest) (models.Todo, error) {
	item, err := scanTodo(r.pool.QueryRow(ctx, `
		update todo
		set title = $2,
		    description = $3,
		    completed = $4,
		    updated_at = now()
		where id = $1
		returning `+todoColumns+`
	`, req.ID, req.Title, req.Description, req.Completed))
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Todo{}, errs.ErrNotFound
	}

	return item, err
}

// Delete removes a todo by id.
func (r *Repo) Delete(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `
		delete from todo
		where id = $1
	`, id)
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return errs.ErrNotFound
	}

	return nil
}

func scanTodo(row pgx.Row) (models.Todo, error) {
	var item models.Todo

	err := row.Scan(
		&item.ID,
		&item.Title,
		&item.Description,
		&item.Completed,
		&item.CreatedAt,
		&item.UpdatedAt,
	)

	return item, err
}
