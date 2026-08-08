package domain_test

import (
	"errors"
	"testing"

	archivedomain "github.com/FlavioVilaca/tracking/internal/telemetryarchive/domain"
	"github.com/stretchr/testify/require"
)

func TestErrUploadVerifyFailed(t *testing.T) {
	require.True(t, errors.Is(archivedomain.ErrUploadVerifyFailed, archivedomain.ErrUploadVerifyFailed))
}
