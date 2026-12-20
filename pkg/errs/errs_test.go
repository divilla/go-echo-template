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

	t.Run("builds validation error without cause", func(t *testing.T) {
		t.Parallel()

		ve := errs.NewValidationErrors()

		assert.Equal(t, http.StatusBadRequest, ve.StatusCode())
		assert.Empty(t, ve.Error())
		assert.False(t, ve.HasErrors())
		assert.NoError(t, ve.Cause())
		assert.NoError(t, ve.Unwrap())

		ve.AddMessage("mes1")
		assert.True(t, ve.HasErrors())

		ve.AddField("f2", "mes3")
		ve.AddField("f1", "mes2")
		ve.AddField("f2", "mes4")

		assert.True(t, ve.HasErrors())
		assert.Equal(t, []string{"mes1"}, ve.Messages)
		assert.Equal(t, map[string][]string{
			"f1": {"mes2"},
			"f2": {"mes3", "mes4"},
		}, ve.Fields)
		assert.EqualError(t, ve, "mes1; f1:mes2; f2:mes3,mes4")
	})

	t.Run("reports HasErrors when only fields are present", func(t *testing.T) {
		t.Parallel()

		ve := errs.NewValidationErrors()
		ve.AddField("title", "title cannot be empty")
		ve.AddField("title", "title must be at least 3 characters")

		assert.True(t, ve.HasErrors())
		assert.Empty(t, ve.Messages)
		assert.Equal(t, map[string][]string{
			"title": {
				"title cannot be empty",
				"title must be at least 3 characters",
			},
		}, ve.Fields)
		assert.EqualError(t, ve, "title:title cannot be empty,title must be at least 3 characters")
	})

	t.Run("attaches and clears cause via WithCause", func(t *testing.T) {
		t.Parallel()

		joined := errors.Join(errFirstCause, errSecondCause)
		ve := errs.NewValidationErrors().WithCause(joined)

		assert.Equal(t, joined, ve.Cause())
		require.ErrorIs(t, ve, errFirstCause)
		require.ErrorIs(t, ve, errSecondCause)

		ve = ve.WithCause(nil)
		assert.NoError(t, ve.Cause())
		assert.NoError(t, ve.Unwrap())
	})
}

func TestErrorStatusConstructors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		buildDefault func() *errs.ErrorResponse
		buildCustom  func() *errs.ErrorResponse
		wantCode     int
		wantDefault  string
	}{
		{
			name:         "bad request",
			buildDefault: func() *errs.ErrorResponse { return errs.NewBadRequest() },
			buildCustom:  func() *errs.ErrorResponse { return errs.NewBadRequest("bad input") },
			wantCode:     http.StatusBadRequest,
			wantDefault:  "Bad Request",
		},
		{
			name:         "unauthorized",
			buildDefault: func() *errs.ErrorResponse { return errs.NewUnauthorized() },
			buildCustom:  func() *errs.ErrorResponse { return errs.NewUnauthorized("invalid token") },
			wantCode:     http.StatusUnauthorized,
			wantDefault:  "Unauthorized",
		},
		{
			name:         "forbidden",
			buildDefault: func() *errs.ErrorResponse { return errs.NewForbidden() },
			buildCustom:  func() *errs.ErrorResponse { return errs.NewForbidden("access denied") },
			wantCode:     http.StatusForbidden,
			wantDefault:  "Forbidden",
		},
		{
			name:         "not found",
			buildDefault: func() *errs.ErrorResponse { return errs.NewNotFound() },
			buildCustom:  func() *errs.ErrorResponse { return errs.NewNotFound("todo not found") },
			wantCode:     http.StatusNotFound,
			wantDefault:  "Not Found",
		},
		{
			name:         "conflict",
			buildDefault: func() *errs.ErrorResponse { return errs.NewConflict() },
			buildCustom:  func() *errs.ErrorResponse { return errs.NewConflict("duplicate title") },
			wantCode:     http.StatusConflict,
			wantDefault:  "Conflict",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertStatusConstructor(t, tc.buildDefault(), tc.buildCustom(), tc.wantCode, tc.wantDefault)
		})
	}
}

func assertStatusConstructor(
	t *testing.T,
	def, custom *errs.ErrorResponse,
	wantCode int,
	wantDefault string,
) {
	t.Helper()

	assert.Equal(t, wantCode, def.StatusCode())
	assert.Equal(t, []string{wantDefault}, def.Messages)
	assert.NoError(t, def.Cause())
	assert.True(t, def.HasErrors())

	custom = custom.WithCause(errFirstCause)
	assert.Equal(t, wantCode, custom.StatusCode())
	assert.Len(t, custom.Messages, 1)
	assert.NotEqual(t, wantDefault, custom.Messages[0])
	assert.Equal(t, errFirstCause, custom.Cause())
	require.ErrorIs(t, custom, errFirstCause)
}

func TestNewErrorAndInternalServerError(t *testing.T) {
	t.Parallel()

	t.Run("internal server error", func(t *testing.T) {
		t.Parallel()

		er := errs.NewInternalServerError()
		assert.Equal(t, http.StatusInternalServerError, er.StatusCode())
		assert.Equal(t, []string{"Internal Server Error"}, er.Messages)
		assert.NoError(t, er.Cause())

		withCause := errs.NewInternalServerError().WithCause(errFirstCause)
		assert.Equal(t, errFirstCause, withCause.Cause())
		require.ErrorIs(t, withCause, errFirstCause)
	})

	t.Run("custom status error", func(t *testing.T) {
		t.Parallel()

		const clientClosedCode = 499

		er := errs.NewError(clientClosedCode, "Client Closed Request")
		assert.Equal(t, clientClosedCode, er.StatusCode())
		assert.Equal(t, []string{"Client Closed Request"}, er.Messages)
		assert.NoError(t, er.Cause())

		noText := errs.NewError(clientClosedCode)
		assert.Equal(t, clientClosedCode, noText.StatusCode())
		assert.Empty(t, noText.Messages)
		assert.False(t, noText.HasErrors())
	})
}
