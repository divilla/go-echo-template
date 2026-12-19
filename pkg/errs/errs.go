package errs

import (
	"errors"
	"fmt"
)

var (
	ErrNilRequest = errors.New("nil request")
	ErrValidation = errors.New("validation error")
	ErrNotFound   = errors.New("not found")
)

func NewValidation(s string) error {
	return fmt.Errorf("%w: %s", ErrValidation, s)
}
