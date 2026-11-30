package todos

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/divilla/go-echo-template/internal/models"
	"github.com/go-playground/validator/v10"
)

var (
	// ErrInvalidInput is returned when request values fail validation.
	ErrInvalidInput = errors.New("invalid todo input")
	// ErrNotFound is returned when a todo does not exist.
	ErrNotFound = errors.New("todo not found")
)

type (
	// Service contains business logic for todos.
	Service struct {
		repo     Repository
		validate *validator.Validate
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
		repo:     repo,
		validate: validator.New(validator.WithRequiredStructEnabled()),
	}
}

// ListTodos returns all todos.
func (s *Service) ListTodos(ctx context.Context) ([]models.Todo, error) {
	return s.repo.List(ctx)
}

// GetTodo validates the request and returns a todo by id.
func (s *Service) GetTodo(ctx context.Context, req models.TodoIDRequest) (models.Todo, error) {
	if err := s.validateStruct(req); err != nil {
		return models.Todo{}, err
	}

	return s.repo.Get(ctx, req.ID)
}

// CreateTodo normalizes, validates, and creates a new todo.
func (s *Service) CreateTodo(ctx context.Context, req models.TodoCreateRequest) (models.Todo, error) {
	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)

	if err := s.validateStruct(req); err != nil {
		return models.Todo{}, err
	}

	return s.repo.Create(ctx, req)
}

// UpdateTodo normalizes, validates, and updates an existing todo.
func (s *Service) UpdateTodo(ctx context.Context, req models.TodoUpdateRequest) (models.Todo, error) {
	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)

	if err := s.validateStruct(req); err != nil {
		return models.Todo{}, err
	}

	return s.repo.Update(ctx, req)
}

// DeleteTodo validates the request and deletes the todo.
func (s *Service) DeleteTodo(ctx context.Context, req models.TodoIDRequest) error {
	if err := s.validateStruct(req); err != nil {
		return err
	}

	return s.repo.Delete(ctx, req.ID)
}

func (s *Service) validateStruct(v any) error {
	if err := s.validate.Struct(v); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return nil
}
