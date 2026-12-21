package httpx

import (
	"context"
	"errors"

	"github.com/divilla/go-echo-template/pkg/errs"
	"github.com/labstack/echo/v5"
)

const (
	// StatusClientClosedRequest is the non-standard HTTP status code (499)
	// used when the client closes the connection before the server responds.
	StatusClientClosedRequest     = 499
	StatusClientClosedRequestText = "Client Closed Request"
)

func BindValidate[T any](c *echo.Context, req *T) error {
	if req == nil {
		return errs.NewInternalServerError().WithCause(errs.ErrNilRequest)
	}

	if err := c.Bind(req); err != nil {
		return err
	}

	return c.Validate(req)
}

func HTTPError(err error) error {
	if err == nil {
		return nil
	}

	if er, ok := errors.AsType[*errs.ErrorResponse](err); ok && er != nil {
		return err
	}

	switch {
	case errors.Is(err, errs.ErrUnauthorized):
		return errs.NewUnauthorized()
	case errors.Is(err, errs.ErrForbidden):
		return errs.NewForbidden()
	case errors.Is(err, errs.ErrNotFound):
		return errs.NewNotFound()
	case errors.Is(err, errs.ErrConflict):
		return errs.NewConflict()
	case errors.Is(err, context.Canceled):
		return errs.NewError(StatusClientClosedRequest, StatusClientClosedRequestText)
	default:
		return errs.NewInternalServerError().WithCause(err)
	}
}
