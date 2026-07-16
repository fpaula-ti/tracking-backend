package domain

import "time"

type transitionRule struct {
	requiresDiscardReason  bool
	requiresRejectionReason bool
	requiresScheduledDate  bool
	requiresPDF            bool
	systemOnly             bool
}

var allowedTransitions = map[Status]map[Status]transitionRule{
	StatusGenerated: {
		StatusProposed:  {},
		StatusDiscarded: {requiresDiscardReason: true},
	},
	StatusProposed: {
		StatusPendingFactoryApproval: {requiresPDF: true},
		StatusDiscarded:              {requiresDiscardReason: true},
	},
	StatusPendingFactoryApproval: {
		StatusApproved: {},
		StatusRejected: {requiresRejectionReason: true},
	},
	StatusApproved: {
		StatusScheduled: {requiresScheduledDate: true},
	},
	StatusScheduled: {
		StatusImplemented: {systemOnly: true},
		StatusDiscarded:   {requiresDiscardReason: true},
	},
}

// TransitionInput carries optional fields validated on status change.
type TransitionInput struct {
	HasPDF               bool
	RejectionReason      *string
	DiscardReason        *string
	FactoryApprovalNotes *string
	ScheduledImplementOn *time.Time
}

func hasNonEmptyString(s *string) bool {
	return s != nil && *s != ""
}

// ValidateTransition checks whether a status change is allowed (skill §4).
func ValidateTransition(from, to Status, in TransitionInput) error {
	targets, ok := allowedTransitions[from]
	if !ok {
		return ErrInvalidTransition
	}
	rule, ok := targets[to]
	if !ok {
		return ErrInvalidTransition
	}
	if rule.requiresPDF && !in.HasPDF {
		return ErrPDFRequired
	}
	if rule.requiresDiscardReason && !hasNonEmptyString(in.DiscardReason) {
		return ErrDiscardReasonRequired
	}
	if rule.requiresRejectionReason && !hasNonEmptyString(in.RejectionReason) {
		return ErrRejectionReasonRequired
	}
	if rule.requiresScheduledDate && in.ScheduledImplementOn == nil {
		return ErrScheduledDateRequired
	}
	return nil
}

// IsTerminal reports whether no further transitions are defined from status.
func IsTerminal(s Status) bool {
	_, ok := allowedTransitions[s]
	return !ok && (s == StatusRejected || s == StatusDiscarded || s == StatusImplemented)
}
