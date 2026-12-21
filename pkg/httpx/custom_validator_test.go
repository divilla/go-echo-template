package httpx_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/divilla/go-echo-template/pkg/errs"
	"github.com/divilla/go-echo-template/pkg/httpx"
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

	t.Run("preserves multiple errors on the same field path without cause", func(t *testing.T) {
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
		assert.Empty(t, ve.Messages)
		require.Len(t, ve.Fields, 1)
		assert.Len(t, ve.Fields["contacts[ab]"], 2)
		assert.True(t, ve.HasErrors())
		assert.NoError(t, ve.Cause())
	})

	t.Run("returns internal server error with cause for non-struct input", func(t *testing.T) {
		t.Parallel()

		err := v.Validate("not-a-struct")
		require.Error(t, err)

		er, ok := errors.AsType[*errs.ErrorResponse](err)
		require.True(t, ok)
		assert.Equal(t, http.StatusInternalServerError, er.StatusCode())
		assert.Error(t, er.Cause())
	})
}
