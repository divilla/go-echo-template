package httpx

import (
	"errors"
	"net/http"

	"github.com/divilla/go-echo-template/pkg/errs"
	"github.com/labstack/echo/v5"
)

func BindValidate[T any](c *echo.Context, req *T) error {
	if req == nil {
		return echo.ErrInternalServerError.Wrap(errs.ErrNilRequest)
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

	if errors.Is(err, errs.ErrValidation) {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error()).Wrap(err)
	}

	if errors.Is(err, errs.ErrNotFound) {
		return echo.ErrNotFound.Wrap(err)
	}

	return echo.ErrInternalServerError.Wrap(err)
}
