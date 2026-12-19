package httpx_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/divilla/go-echo-template/pkg/errs"
	"github.com/divilla/go-echo-template/pkg/httpx"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCustomValidator(t *testing.T) {
	t.Parallel()

	type mapPayload struct {
		Contacts map[string]string `json:"contacts" validate:"dive,keys,min=3,endkeys,email"`
	}

	v, err := httpx.NewValidator()
	require.NoError(t, err)

	t.Run("preserves multiple errors on the same field path", func(t *testing.T) {
		t.Parallel()

		err := v.Validate(&mapPayload{
			Contacts: map[string]string{
				"ab": "not-an-email",
			},
		})
		require.Error(t, err)

		ve, ok := errors.AsType[*errs.ErrorResponse](err)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, ve.StatusCode())
		assert.Equal(t, "validation errors", ve.Error())
		assert.Len(t, ve.Errors, 2)
		assert.Equal(t, "contacts[ab]", ve.Errors[0].Field)
		assert.Equal(t, "contacts[ab]", ve.Errors[1].Field)
	})

	t.Run("returns internal server error for non-struct input", func(t *testing.T) {
		t.Parallel()

		err := v.Validate("not-a-struct")
		require.Error(t, err)
		assert.Equal(t, http.StatusInternalServerError, echo.StatusCode(err))
	})
}
