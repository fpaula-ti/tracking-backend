package domain

import (
	"errors"
	"testing"
)

func TestRoute_RequireOperableForExecutionStart_approvedPublishedActive(t *testing.T) {
	r := &Route{
		Status:            RouteStatusPublished,
		OperationalStatus: OperationalActive,
		ApprovalStatus:    ApprovalApproved,
	}
	if err := r.RequireOperableForExecutionStart(); err != nil {
		t.Fatal(err)
	}
}

func TestRoute_RequireOperableForExecutionStart_awaitingApproval(t *testing.T) {
	r := &Route{
		Status:            RouteStatusPublished,
		OperationalStatus: OperationalActive,
		ApprovalStatus:    ApprovalAwaitingApproval,
	}
	err := r.RequireOperableForExecutionStart()
	var rno *RouteNotOperableError
	if !errors.As(err, &rno) || rno.Reason != "awaiting_approval" {
		t.Fatalf("got %v", err)
	}
}
