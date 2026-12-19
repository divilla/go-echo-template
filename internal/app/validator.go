package app

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"github.com/go-playground/locales/en"
	ut "github.com/go-playground/universal-translator"
	"github.com/go-playground/validator/v10"
	enTranslations "github.com/go-playground/validator/v10/translations/en"
	"github.com/labstack/echo/v5"
)

const jsonTagParts = 2

var ErrTranslatorNotFound = errors.New("english validator translator not found")

type CustomValidator struct {
	validator *validator.Validate
	trans     ut.Translator
}

type ValidationError struct {
	Fields map[string]string
	err    error
}

func (e *ValidationError) Error() string {
	return "validation errors"
}

func (e *ValidationError) StatusCode() int {
	return http.StatusBadRequest
}

func (e *ValidationError) Unwrap() error {
	return e.err
}

func newValidator() (*CustomValidator, error) {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", jsonTagParts)[0]
		if name == "-" || name == "" {
			return fld.Name
		}

		return name
	})

	enLocale := en.New()
	uni := ut.New(enLocale, enLocale)

	trans, found := uni.GetTranslator("en")
	if !found {
		return nil, ErrTranslatorNotFound
	}

	if err := enTranslations.RegisterDefaultTranslations(v, trans); err != nil {
		return nil, fmt.Errorf("register validator translations: %w", err)
	}

	return &CustomValidator{
		validator: v,
		trans:     trans,
	}, nil
}

func (cv *CustomValidator) Validate(i any) error {
	err := cv.validator.Struct(i)
	if err == nil {
		return nil
	}

	if validationErrs, ok := errors.AsType[validator.ValidationErrors](err); ok {
		fields := make(map[string]string, len(validationErrs))
		for _, fe := range validationErrs {
			fields[fieldPath(fe)] = fe.Translate(cv.trans)
		}

		return &ValidationError{
			Fields: fields,
			err:    err,
		}
	}

	return echo.ErrInternalServerError.Wrap(err)
}

func fieldPath(fe validator.FieldError) string {
	if _, rest, ok := strings.Cut(fe.Namespace(), "."); ok && rest != "" {
		return rest
	}

	return fe.Field()
}
