package domain

import "errors"

var (
	ErrSimulationNotFound              = errors.New("simulation not found")
	ErrInvalidTransition               = errors.New("invalid simulation status transition")
	ErrCrossClientRoute                = errors.New("input route does not belong to client")
	ErrEmptyInputRoutes                = errors.New("at least one input route is required")
	ErrCapacityExceeded                = errors.New("proposed route exceeds vehicle capacity")
	ErrDiscardReasonRequired           = errors.New("discard_reason is required")
	ErrRejectionReasonRequired         = errors.New("rejection_reason is required")
	ErrScheduledDateRequired           = errors.New("scheduled_implement_on is required")
	ErrPDFRequired                     = errors.New("proposal PDF must exist before pending factory approval")
	ErrProductionApplyNotImplemented   = errors.New("production apply not implemented")
	ErrInvalidSimulationType           = errors.New("invalid simulation type")
	ErrInvalidSimulationName           = errors.New("simulation name is required")
	ErrSimulationResultNotFound        = errors.New("simulation result not found")
)
