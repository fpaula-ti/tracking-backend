package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/occurrence/domain"
)

func TestSeverityValid(t *testing.T) {
	t.Parallel()
	require.True(t, domain.SeverityHigh.Valid())
	require.False(t, domain.Severity("urgent").Valid())
}

func TestCategoryValid(t *testing.T) {
	t.Parallel()
	require.True(t, domain.CategoryDelay.Valid())
	require.False(t, domain.Category("fire").Valid())
}

func TestStatusValid(t *testing.T) {
	t.Parallel()
	require.True(t, domain.StatusResolved.Valid())
	require.False(t, domain.Status("pending").Valid())
}

func TestOccurrenceEnsureMutable(t *testing.T) {
	t.Parallel()
	open := domain.Occurrence{Status: domain.StatusOpen}
	require.NoError(t, open.EnsureMutable())
	closed := domain.Occurrence{Status: domain.StatusClosed}
	require.ErrorIs(t, closed.EnsureMutable(), domain.ErrOccurrenceClosed)
}

func TestOccurrenceEnsureOpen(t *testing.T) {
	t.Parallel()
	require.NoError(t, (domain.Occurrence{Status: domain.StatusOpen}).EnsureOpen())
	require.ErrorIs(t, (domain.Occurrence{Status: domain.StatusInProgress}).EnsureOpen(), domain.ErrOccurrenceNotOpen)
}

func TestCanTransition(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		from domain.Status
		to   domain.Status
		want bool
	}{
		{"open_to_progress", domain.StatusOpen, domain.StatusInProgress, true},
		{"open_to_closed", domain.StatusOpen, domain.StatusClosed, true},
		{"in_progress_to_resolved", domain.StatusInProgress, domain.StatusResolved, true},
		{"resolved_to_closed", domain.StatusResolved, domain.StatusClosed, true},
		{"closed_to_open", domain.StatusClosed, domain.StatusOpen, false},
		{"resolved_to_open", domain.StatusResolved, domain.StatusOpen, false},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.want, domain.CanTransition(tt.from, tt.to))
		})
	}
}
