package infrastructure_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/passenger/infrastructure"
)

func TestNullVehiclePositionReader_ReturnsNil(t *testing.T) {
	t.Parallel()
	var reader infrastructure.NullVehiclePositionReader
	got, err := reader.GetLastPosition(context.Background(), uuid.New(), uuid.New())
	require.NoError(t, err)
	assert.Nil(t, got)
}
