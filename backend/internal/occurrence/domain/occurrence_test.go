package domain

import "testing"

func TestCanTransition(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		from Status
		to   Status
		want bool
	}{
		{"open_to_progress", StatusOpen, StatusInProgress, true},
		{"open_to_closed", StatusOpen, StatusClosed, true},
		{"in_progress_to_resolved", StatusInProgress, StatusResolved, true},
		{"resolved_to_closed", StatusResolved, StatusClosed, true},
		{"closed_to_open", StatusClosed, StatusOpen, false},
		{"resolved_to_open", StatusResolved, StatusOpen, false},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := CanTransition(tt.from, tt.to); got != tt.want {
				t.Fatalf("CanTransition(%s,%s) = %v want %v", tt.from, tt.to, got, tt.want)
			}
		})
	}
}
