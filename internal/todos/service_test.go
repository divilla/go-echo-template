package todos

import (
	"context"
	"errors"
	"testing"

	"github.com/divilla/go-echo-template/internal/models"
	"github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errDBFailure = errors.New("db failure")

func TestServiceRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	repo := &fakeTodoRepository{}
	service := NewService(repo)
	ctx := context.Background()

	_, err := service.GetTodo(ctx, models.TodoIDRequest{ID: 0})
	assertValidationError(t, err, "ID", "gt")

	_, err = service.GetTodo(ctx, models.TodoIDRequest{ID: -5})
	assertValidationError(t, err, "ID", "gt")

	_, err = service.CreateTodo(ctx, models.TodoCreateRequest{Title: "   ", Description: "desc"})
	assertValidationError(t, err, "Title", "required")

	_, err = service.UpdateTodo(ctx, models.TodoUpdateRequest{ID: 0, Title: "Valid"})
	assertValidationError(t, err, "ID", "gt")

	_, err = service.UpdateTodo(ctx, models.TodoUpdateRequest{ID: 1, Title: " \t\n "})
	assertValidationError(t, err, "Title", "required")

	err = service.DeleteTodo(ctx, models.TodoIDRequest{ID: 0})
	assertValidationError(t, err, "ID", "gt")

	err = service.DeleteTodo(ctx, models.TodoIDRequest{ID: -1})
	assertValidationError(t, err, "ID", "gt")

	assert.Equal(t, 0, repo.calls)
}

func TestServiceNormalizesAndDelegatesRequests(t *testing.T) {
	t.Parallel()

	repo := &fakeTodoRepository{}
	service := NewService(repo)
	ctx := context.Background()

	items, err := service.ListTodos(ctx)
	require.NoError(t, err)
	assert.True(t, repo.listed)
	assert.Empty(t, items)

	got, err := service.GetTodo(ctx, models.TodoIDRequest{ID: 7})
	require.NoError(t, err)
	assert.Equal(t, int64(7), repo.gotID)
	assert.Equal(t, int64(7), got.ID)

	created, err := service.CreateTodo(ctx, models.TodoCreateRequest{
		Title:       "  Buy milk  ",
		Description: "  2 liters  ",
		Completed:   true,
	})
	require.NoError(t, err)
	assert.Equal(t, models.TodoCreateRequest{
		Title:       "Buy milk",
		Description: "2 liters",
		Completed:   true,
	}, repo.createdReq)
	assert.Equal(t, "Buy milk", created.Title)
	assert.Equal(t, "2 liters", created.Description)
	assert.True(t, created.Completed)

	updated, err := service.UpdateTodo(ctx, models.TodoUpdateRequest{
		ID:          7,
		Title:       "  Buy oat milk  ",
		Description: "  unsweetened  ",
		Completed:   false,
	})
	require.NoError(t, err)
	assert.Equal(t, models.TodoUpdateRequest{
		ID:          7,
		Title:       "Buy oat milk",
		Description: "unsweetened",
		Completed:   false,
	}, repo.updatedReq)
	assert.Equal(t, int64(7), updated.ID)
	assert.Equal(t, "Buy oat milk", updated.Title)
	assert.Equal(t, "unsweetened", updated.Description)
	assert.False(t, updated.Completed)

	err = service.DeleteTodo(ctx, models.TodoIDRequest{ID: 7})
	require.NoError(t, err)
	assert.Equal(t, int64(7), repo.deletedID)
}

func TestServicePropagatesRepositoryErrors(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	repo := &fakeTodoRepository{err: ErrNotFound}
	service := NewService(repo)

	_, err := service.GetTodo(ctx, models.TodoIDRequest{ID: 42})
	require.ErrorIs(t, err, ErrNotFound)

	_, err = service.UpdateTodo(ctx, models.TodoUpdateRequest{ID: 42, Title: "Title"})
	require.ErrorIs(t, err, ErrNotFound)

	err = service.DeleteTodo(ctx, models.TodoIDRequest{ID: 42})
	require.ErrorIs(t, err, ErrNotFound)

	repo.err = errDBFailure
	_, err = service.ListTodos(ctx)
	require.ErrorIs(t, err, errDBFailure)

	_, err = service.CreateTodo(ctx, models.TodoCreateRequest{Title: "Title"})
	require.ErrorIs(t, err, errDBFailure)
}

func assertValidationError(t *testing.T, err error, field, tag string) {
	t.Helper()
	require.ErrorIs(t, err, ErrInvalidInput)

	var ve validator.ValidationErrors
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve, 1)
	assert.Equal(t, field, ve[0].Field())
	assert.Equal(t, tag, ve[0].Tag())
}

type fakeTodoRepository struct {
	calls      int
	listed     bool
	gotID      int64
	deletedID  int64
	createdReq models.TodoCreateRequest
	updatedReq models.TodoUpdateRequest
	err        error
}

func (r *fakeTodoRepository) List(_ context.Context) ([]models.Todo, error) {
	r.calls++
	r.listed = true

	if r.err != nil {
		return nil, r.err
	}

	return []models.Todo{}, nil
}

func (r *fakeTodoRepository) Get(_ context.Context, id int64) (models.Todo, error) {
	r.calls++
	r.gotID = id

	if r.err != nil {
		return models.Todo{}, r.err
	}

	return models.Todo{ID: id, Title: "Todo"}, nil
}

func (r *fakeTodoRepository) Create(_ context.Context, req models.TodoCreateRequest) (models.Todo, error) {
	r.calls++
	r.createdReq = req

	if r.err != nil {
		return models.Todo{}, r.err
	}

	return models.Todo{
		ID:          1,
		Title:       req.Title,
		Description: req.Description,
		Completed:   req.Completed,
	}, nil
}

func (r *fakeTodoRepository) Update(_ context.Context, req models.TodoUpdateRequest) (models.Todo, error) {
	r.calls++
	r.updatedReq = req

	if r.err != nil {
		return models.Todo{}, r.err
	}

	return models.Todo{
		ID:          req.ID,
		Title:       req.Title,
		Description: req.Description,
		Completed:   req.Completed,
	}, nil
}

func (r *fakeTodoRepository) Delete(_ context.Context, id int64) error {
	r.calls++
	r.deletedID = id

	return r.err
}
