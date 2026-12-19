package errs_test

import (
	"testing"

	"github.com/divilla/go-echo-template/pkg/errs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewValidation(t *testing.T) {
	t.Parallel()

	err := errs.NewValidation("title cannot be empty")

	require.ErrorIs(t, err, errs.ErrValidation)
	assert.EqualError(t, err, "validation error: title cannot be empty")
}
