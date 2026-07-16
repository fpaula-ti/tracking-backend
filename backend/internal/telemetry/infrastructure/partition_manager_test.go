package infrastructure

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNewPartitionManager_DefaultRetention(t *testing.T) {
	m := NewPartitionManager(nil, 0)
	require.Equal(t, 6, m.RetentionMonths)
}

func TestPartitionManager_nowUTC(t *testing.T) {
	fixed := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	m := &PartitionManager{now: func() time.Time { return fixed }}
	require.Equal(t, fixed, m.now())
}
