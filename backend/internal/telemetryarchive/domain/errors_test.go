package domain

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestErrUploadVerifyFailed(t *testing.T) {
	require.True(t, errors.Is(ErrUploadVerifyFailed, ErrUploadVerifyFailed))
}
