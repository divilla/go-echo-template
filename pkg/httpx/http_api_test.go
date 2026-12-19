package httpx_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/divilla/go-echo-template/pkg/errs"
	"github.com/divilla/go-echo-template/pkg/httpx"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	errValidationFailed = errors.New("failed validation")
	errUnexpected       = errors.New("boom")
)

type stubValidator struct {
	err error
}

func (s stubValidator) Validate(_ any) error {
	return s.err
}

type samplePayload struct {
	Title string `json:"title"`
}

func TestBindValidate(t *testing.T) {
	t.Parallel()

	t.Run("rejects nil request", func(t *testing.T) {
		t.Parallel()

		e := echo.New()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", http.NoBody)
		c := e.NewContext(req, httptest.NewRecorder())

		var payload *samplePayload

		err := httpx.BindValidate(c, payload)
		require.ErrorIs(t, err, errs.ErrNilRequest)
		assert.Equal(t, http.StatusInternalServerError, echo.StatusCode(err))
	})

	t.Run("returns bind error on invalid json", func(t *testing.T) {
		t.Parallel()

		e := echo.New()
		e.Validator = stubValidator{}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader("{bad"))
		req.Header.Set("Content-Type", "application/json")
		c := e.NewContext(req, httptest.NewRecorder())

		var payload samplePayload

		err := httpx.BindValidate(c, &payload)
		require.Error(t, err)
		assert.Equal(t, http.StatusBadRequest, echo.StatusCode(err))
	})

	t.Run("returns validator error", func(t *testing.T) {
		t.Parallel()

		e := echo.New()
		e.Validator = stubValidator{err: errValidationFailed}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(`{"title":"ok"}`))
		req.Header.Set("Content-Type", "application/json")
		c := e.NewContext(req, httptest.NewRecorder())

		var payload samplePayload

		err := httpx.BindValidate(c, &payload)
		require.ErrorIs(t, err, errValidationFailed)
	})

	t.Run("binds and validates valid payload", func(t *testing.T) {
		t.Parallel()

		e := echo.New()
		e.Validator = stubValidator{}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(`{"title":"Buy milk"}`))
		req.Header.Set("Content-Type", "application/json")
		c := e.NewContext(req, httptest.NewRecorder())

		var payload samplePayload

		require.NoError(t, httpx.BindValidate(c, &payload))
		assert.Equal(t, "Buy milk", payload.Title)
	})
}

func TestHTTPError(t *testing.T) {
	t.Parallel()

	t.Run("returns nil for nil error", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, httpx.HTTPError(nil))
	})

	t.Run("passes through ErrorResponse unchanged", func(t *testing.T) {
		t.Parallel()

		src := errs.NewValidationErrors()
		src.Add("title", "title cannot be empty")

		err := httpx.HTTPError(src)

		ve, ok := errors.AsType[*errs.ErrorResponse](err)
		require.True(t, ok)
		assert.Same(t, src, ve)
		assert.Equal(t, http.StatusBadRequest, echo.StatusCode(err))
		assert.Equal(t, []errs.FieldError{
			{Field: "title", Message: "title cannot be empty"},
		}, ve.Errors)
	})

	t.Run("maps not found error to 404", func(t *testing.T) {
		t.Parallel()

		err := httpx.HTTPError(errs.ErrNotFound)

		require.ErrorIs(t, err, errs.ErrNotFound)
		assert.Equal(t, http.StatusNotFound, echo.StatusCode(err))
	})

	t.Run("maps canceled context to 499", func(t *testing.T) {
		t.Parallel()

		err := httpx.HTTPError(fmt.Errorf("query failed: %w", context.Canceled))

		require.ErrorIs(t, err, context.Canceled)

		he, ok := errors.AsType[*echo.HTTPError](err)
		require.True(t, ok)
		assert.Equal(t, httpx.StatusClientClosedRequest, he.Code)
		assert.Equal(t, httpx.StatusClientClosedRequestText, he.Message)
	})

	t.Run("maps unexpected error to 500", func(t *testing.T) {
		t.Parallel()

		err := httpx.HTTPError(errUnexpected)

		require.ErrorIs(t, err, errUnexpected)
		assert.Equal(t, http.StatusInternalServerError, echo.StatusCode(err))
	})
}
