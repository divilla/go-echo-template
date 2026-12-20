package todos

import (
	"context"
	"strings"

	"github.com/divilla/go-echo-template/internal/models"
	"github.com/divilla/go-echo-template/pkg/errs"
)

type (
	// Service contains business logic for todos.
	Service struct {
		repo Repository
	}

	// Repository defines persistence operations required by Service.
	Repository interface {
		List(ctx context.Context) ([]models.Todo, error)
		Get(ctx context.Context, id int64) (models.Todo, error)
		Create(ctx context.Context, req models.TodoCreateRequest) (models.Todo, error)
		Update(ctx context.Context, req models.TodoUpdateRequest) (models.Todo, error)
		Delete(ctx context.Context, id int64) error
	}
)

// NewService creates a new todo service.
func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
	}
}

// ListTodos returns all todos.
func (s *Service) ListTodos(ctx context.Context) ([]models.Todo, error) {
	return s.repo.List(ctx)
}

// GetTodo returns a todo by id.
func (s *Service) GetTodo(ctx context.Context, req models.TodoIDRequest) (models.Todo, error) {
	return s.repo.Get(ctx, req.ID)
}

// CreateTodo normalizes, validates, and creates a new todo.
func (s *Service) CreateTodo(ctx context.Context, req models.TodoCreateRequest) (models.Todo, error) {
	e := errs.NewValidationErrors()

	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		e.AddField("title", "title cannot be empty")
	}

	req.Description = strings.TrimSpace(req.Description)

	if e.HasErrors() {
		return models.Todo{}, e
	}

	return s.repo.Create(ctx, req)
}

// UpdateTodo normalizes, validates, and updates an existing todo.
func (s *Service) UpdateTodo(ctx context.Context, req models.TodoUpdateRequest) (models.Todo, error) {
	e := errs.NewValidationErrors()

	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		e.AddField("title", "title cannot be empty")
	}

	req.Description = strings.TrimSpace(req.Description)

	if e.HasErrors() {
		return models.Todo{}, e
	}

	return s.repo.Update(ctx, req)
}

// DeleteTodo deletes a todo by id.
func (s *Service) DeleteTodo(ctx context.Context, req models.TodoIDRequest) error {
	return s.repo.Delete(ctx, req.ID)
}
