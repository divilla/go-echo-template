package errs_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/divilla/go-echo-template/pkg/errs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	errFirstCause  = errors.New("first cause")
	errSecondCause = errors.New("second cause")
)

func TestNewValidationErrors(t *testing.T) {
	t.Parallel()

	t.Run("builds validation error without wrapped cause", func(t *testing.T) {
		t.Parallel()

		ve := errs.NewValidationErrors()

		assert.Equal(t, http.StatusBadRequest, ve.StatusCode())
		assert.EqualError(t, ve, "validation errors")
		assert.False(t, ve.HasErrors())
		assert.NoError(t, ve.Unwrap())

		ve.Add("title", "title cannot be empty")
		ve.Add("title", "title must be at least 3 characters")

		assert.True(t, ve.HasErrors())
		assert.Equal(t, []errs.FieldError{
			{Field: "title", Message: "title cannot be empty"},
			{Field: "title", Message: "title must be at least 3 characters"},
		}, ve.Errors)
	})

	t.Run("wraps multiple causes", func(t *testing.T) {
		t.Parallel()

		ve := errs.NewValidationErrors(errFirstCause, errSecondCause)

		require.ErrorIs(t, ve, errFirstCause)
		require.ErrorIs(t, ve, errSecondCause)
	})
}
