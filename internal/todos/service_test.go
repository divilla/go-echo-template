package todos

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/divilla/go-echo-template/internal/models"
	"github.com/divilla/go-echo-template/pkg/errs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testTodoID    int64 = 7
	testCreatedID int64 = 1
)

var errDBFailure = errors.New("db failure")

func TestServiceListTodos(t *testing.T) {
	t.Parallel()

	repo := &fakeTodoRepository{}
	service := NewService(repo)

	items, err := service.ListTodos(t.Context())

	require.NoError(t, err)
	assert.True(t, repo.listed)
	assert.Empty(t, items)
}

func TestServiceGetTodo(t *testing.T) {
	t.Parallel()

	repo := &fakeTodoRepository{}
	service := NewService(repo)

	got, err := service.GetTodo(t.Context(), models.TodoIDRequest{ID: testTodoID})

	require.NoError(t, err)
	assert.Equal(t, testTodoID, repo.gotID)
	assert.Equal(t, testTodoID, got.ID)
}

func TestServiceCreateTodoNormalizesAndDelegates(t *testing.T) {
	t.Parallel()

	repo := &fakeTodoRepository{}
	service := NewService(repo)
	req := models.TodoCreateRequest{
		Title:       "  Buy milk  ",
		Description: "  2 liters  ",
		Completed:   true,
	}

	created, err := service.CreateTodo(t.Context(), req)

	require.NoError(t, err)
	assert.Equal(t, "  Buy milk  ", req.Title)
	assert.Equal(t, "  2 liters  ", req.Description)
	assert.Equal(t, models.TodoCreateRequest{
		Title:       "Buy milk",
		Description: "2 liters",
		Completed:   true,
	}, repo.createdReq)
	assert.Equal(t, models.Todo{
		ID:          testCreatedID,
		Title:       "Buy milk",
		Description: "2 liters",
		Completed:   true,
	}, created)
}

func TestServiceUpdateTodoNormalizesAndDelegates(t *testing.T) {
	t.Parallel()

	repo := &fakeTodoRepository{}
	service := NewService(repo)
	req := models.TodoUpdateRequest{
		ID:          testTodoID,
		Title:       "  Buy oat milk  ",
		Description: "  unsweetened  ",
		Completed:   false,
	}

	updated, err := service.UpdateTodo(t.Context(), req)

	require.NoError(t, err)
	assert.Equal(t, "  Buy oat milk  ", req.Title)
	assert.Equal(t, "  unsweetened  ", req.Description)
	assert.Equal(t, models.TodoUpdateRequest{
		ID:          testTodoID,
		Title:       "Buy oat milk",
		Description: "unsweetened",
		Completed:   false,
	}, repo.updatedReq)
	assert.Equal(t, models.Todo{
		ID:          testTodoID,
		Title:       "Buy oat milk",
		Description: "unsweetened",
		Completed:   false,
	}, updated)
}

func TestServiceDeleteTodo(t *testing.T) {
	t.Parallel()

	repo := &fakeTodoRepository{}
	service := NewService(repo)

	err := service.DeleteTodo(t.Context(), models.TodoIDRequest{ID: testTodoID})

	require.NoError(t, err)
	assert.Equal(t, testTodoID, repo.deletedID)
}

func TestServiceRejectsBlankTitle(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		title string
	}{
		{name: "empty", title: ""},
		{name: "spaces", title: "   "},
		{name: "tabs and newlines", title: " \t\n "},
	}

	for _, tc := range cases {
		t.Run("create/"+tc.name, func(t *testing.T) {
			t.Parallel()

			repo := &fakeTodoRepository{}
			service := NewService(repo)

			_, err := service.CreateTodo(t.Context(), models.TodoCreateRequest{
				Title:       tc.title,
				Description: "desc",
			})

			assertBlankTitleError(t, err, repo)
		})

		t.Run("update/"+tc.name, func(t *testing.T) {
			t.Parallel()

			repo := &fakeTodoRepository{}
			service := NewService(repo)

			_, err := service.UpdateTodo(t.Context(), models.TodoUpdateRequest{
				ID:          testTodoID,
				Title:       tc.title,
				Description: "desc",
			})

			assertBlankTitleError(t, err, repo)
		})
	}
}

func TestServicePropagatesRepositoryErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		errs []error
		call func(ctx context.Context, s *Service) error
	}{
		{
			name: "list",
			errs: []error{errDBFailure},
			call: func(ctx context.Context, s *Service) error {
				_, err := s.ListTodos(ctx)

				return err
			},
		},
		{
			name: "get",
			errs: []error{errs.ErrNotFound, errDBFailure},
			call: func(ctx context.Context, s *Service) error {
				_, err := s.GetTodo(ctx, models.TodoIDRequest{ID: testTodoID})

				return err
			},
		},
		{
			name: "create",
			errs: []error{errDBFailure},
			call: func(ctx context.Context, s *Service) error {
				_, err := s.CreateTodo(ctx, models.TodoCreateRequest{Title: "Title"})

				return err
			},
		},
		{
			name: "update",
			errs: []error{errs.ErrNotFound, errDBFailure},
			call: func(ctx context.Context, s *Service) error {
				_, err := s.UpdateTodo(ctx, models.TodoUpdateRequest{ID: testTodoID, Title: "Title"})

				return err
			},
		},
		{
			name: "delete",
			errs: []error{errs.ErrNotFound, errDBFailure},
			call: func(ctx context.Context, s *Service) error {
				return s.DeleteTodo(ctx, models.TodoIDRequest{ID: testTodoID})
			},
		},
	}

	for _, tc := range cases {
		for _, wantErr := range tc.errs {
			t.Run(tc.name+"/"+wantErr.Error(), func(t *testing.T) {
				t.Parallel()

				service := NewService(&fakeTodoRepository{err: wantErr})

				err := tc.call(t.Context(), service)

				require.ErrorIs(t, err, wantErr)
			})
		}
	}
}

func assertBlankTitleError(t *testing.T, err error, repo *fakeTodoRepository) {
	t.Helper()

	ve, ok := errors.AsType[*errs.ErrorResponse](err)
	require.True(t, ok)
	assert.Equal(t, http.StatusBadRequest, ve.StatusCode())
	assert.EqualError(t, ve, "validation errors")
	assert.Equal(t, []errs.FieldError{
		{Field: "title", Message: "title cannot be empty"},
	}, ve.Errors)
	assert.Zero(t, repo.calls)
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
		ID:          testCreatedID,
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
