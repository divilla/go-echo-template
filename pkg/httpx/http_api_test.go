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

		er, ok := errors.AsType[*errs.ErrorResponse](err)
		require.True(t, ok)
		assert.Equal(t, http.StatusInternalServerError, er.StatusCode())
		assert.Equal(t, errs.ErrNilRequest, er.Cause())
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
		src.AddField("title", "title cannot be empty")

		err := httpx.HTTPError(src)

		ve, ok := errors.AsType[*errs.ErrorResponse](err)
		require.True(t, ok)
		assert.Same(t, src, ve)
		assert.Equal(t, http.StatusBadRequest, echo.StatusCode(err))
		assert.NoError(t, ve.Cause())
		assert.Equal(t, map[string][]string{
			"title": {"title cannot be empty"},
		}, ve.Fields)
	})

	t.Run("maps canceled context to 499 without cause", func(t *testing.T) {
		t.Parallel()

		err := httpx.HTTPError(fmt.Errorf("query failed: %w", context.Canceled))

		er, ok := errors.AsType[*errs.ErrorResponse](err)
		require.True(t, ok)
		assert.Equal(t, httpx.StatusClientClosedRequest, er.StatusCode())
		assert.Equal(t, []string{httpx.StatusClientClosedRequestText}, er.Messages)
		assert.NoError(t, er.Cause())
	})

	t.Run("maps unexpected error to 500 with cause", func(t *testing.T) {
		t.Parallel()

		err := httpx.HTTPError(errUnexpected)

		require.ErrorIs(t, err, errUnexpected)

		er, ok := errors.AsType[*errs.ErrorResponse](err)
		require.True(t, ok)
		assert.Equal(t, http.StatusInternalServerError, er.StatusCode())
		assert.Equal(t, []string{"Internal Server Error"}, er.Messages)
		assert.Equal(t, errUnexpected, er.Cause())
	})
}

func TestHTTPErrorSentinels(t *testing.T) {
	t.Parallel()

	sentinelCases := []struct {
		name        string
		sentinel    error
		wantCode    int
		wantMessage string
	}{
		{name: "unauthorized", sentinel: errs.ErrUnauthorized, wantCode: http.StatusUnauthorized, wantMessage: "Unauthorized"},
		{name: "forbidden", sentinel: errs.ErrForbidden, wantCode: http.StatusForbidden, wantMessage: "Forbidden"},
		{name: "not found", sentinel: errs.ErrNotFound, wantCode: http.StatusNotFound, wantMessage: "Not Found"},
		{name: "conflict", sentinel: errs.ErrConflict, wantCode: http.StatusConflict, wantMessage: "Conflict"},
	}

	for _, tc := range sentinelCases {
		t.Run("maps "+tc.name+" sentinel without cause", func(t *testing.T) {
			t.Parallel()

			err := httpx.HTTPError(fmt.Errorf("wrapped: %w", tc.sentinel))

			er, ok := errors.AsType[*errs.ErrorResponse](err)
			require.True(t, ok)
			assert.Equal(t, tc.wantCode, er.StatusCode())
			assert.Equal(t, []string{tc.wantMessage}, er.Messages)
			assert.NoError(t, er.Cause())
		})
	}
}
