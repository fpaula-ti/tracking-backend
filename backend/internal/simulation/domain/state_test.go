package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/simulation/domain"
)

func strPtr(s string) *string { return &s }

func datePtr(t time.Time) *time.Time { return &t }

func TestValidateTransition_validPaths(t *testing.T) {
	t.Parallel()
	scheduled := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	cases := []struct {
		from domain.Status
		to   domain.Status
		in   domain.TransitionInput
	}{
		{domain.StatusGenerated, domain.StatusProposed, domain.TransitionInput{}},
		{domain.StatusGenerated, domain.StatusDiscarded, domain.TransitionInput{DiscardReason: strPtr("obsolete")}},
		{domain.StatusProposed, domain.StatusPendingFactoryApproval, domain.TransitionInput{HasPDF: true}},
		{domain.StatusProposed, domain.StatusDiscarded, domain.TransitionInput{DiscardReason: strPtr("redo")}},
		{domain.StatusPendingFactoryApproval, domain.StatusApproved, domain.TransitionInput{}},
		{domain.StatusPendingFactoryApproval, domain.StatusRejected, domain.TransitionInput{RejectionReason: strPtr("factory said no")}},
		{domain.StatusApproved, domain.StatusScheduled, domain.TransitionInput{ScheduledImplementOn: datePtr(scheduled)}},
		{domain.StatusScheduled, domain.StatusImplemented, domain.TransitionInput{}},
		{domain.StatusScheduled, domain.StatusDiscarded, domain.TransitionInput{DiscardReason: strPtr("cancelled")}},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(string(tc.from)+"->"+string(tc.to), func(t *testing.T) {
			t.Parallel()
			err := domain.ValidateTransition(tc.from, tc.to, tc.in)
			require.NoError(t, err)
		})
	}
}

func TestValidateTransition_invalidPaths(t *testing.T) {
	t.Parallel()
	assert.ErrorIs(t, domain.ValidateTransition(domain.StatusProposed, domain.StatusApproved, domain.TransitionInput{}), domain.ErrInvalidTransition)
	assert.ErrorIs(t, domain.ValidateTransition(domain.StatusGenerated, domain.StatusImplemented, domain.TransitionInput{}), domain.ErrInvalidTransition)
	assert.ErrorIs(t, domain.ValidateTransition(domain.StatusRejected, domain.StatusProposed, domain.TransitionInput{}), domain.ErrInvalidTransition)
}

func TestValidateTransition_requiredFields(t *testing.T) {
	t.Parallel()
	assert.ErrorIs(t,
		domain.ValidateTransition(domain.StatusGenerated, domain.StatusDiscarded, domain.TransitionInput{}),
		domain.ErrDiscardReasonRequired,
	)
	assert.ErrorIs(t,
		domain.ValidateTransition(domain.StatusPendingFactoryApproval, domain.StatusRejected, domain.TransitionInput{}),
		domain.ErrRejectionReasonRequired,
	)
	assert.ErrorIs(t,
		domain.ValidateTransition(domain.StatusApproved, domain.StatusScheduled, domain.TransitionInput{}),
		domain.ErrScheduledDateRequired,
	)
	assert.ErrorIs(t,
		domain.ValidateTransition(domain.StatusProposed, domain.StatusPendingFactoryApproval, domain.TransitionInput{HasPDF: false}),
		domain.ErrPDFRequired,
	)
}

func TestIsTerminal(t *testing.T) {
	t.Parallel()
	assert.True(t, domain.IsTerminal(domain.StatusImplemented))
	assert.True(t, domain.IsTerminal(domain.StatusRejected))
	assert.True(t, domain.IsTerminal(domain.StatusDiscarded))
	assert.False(t, domain.IsTerminal(domain.StatusGenerated))
}
