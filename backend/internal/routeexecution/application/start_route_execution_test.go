package application

import (
	"errors"
	"testing"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

func TestStartRouteExecution_approvedPublishedActive_ok(t *testing.T) {
	uc := NewStartRouteExecutionUseCase()
	in := RouteOperabilityInput{
		Exists:            true,
		Status:            "published",
		OperationalStatus: "active",
		ApprovalStatus:    "approved",
		ClientStatus:      "active",
	}
	if err := uc.Execute(in); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestStartRouteExecution_awaitingApproval_rejected(t *testing.T) {
	uc := NewStartRouteExecutionUseCase()
	in := RouteOperabilityInput{
		Exists:            true,
		Status:            "published",
		OperationalStatus: "active",
		ApprovalStatus:    "awaiting_approval",
		ClientStatus:      "active",
	}
	err := uc.Execute(in)
	var coded *rexecd.CodedError
	if !errors.As(err, &coded) {
		t.Fatalf("expected CodedError, got %v", err)
	}
	if coded.Code != rexecd.ErrCodeRouteNotOperable || coded.Message != "route not operable: awaiting_approval" {
		t.Fatalf("coded error: %#v", coded)
	}
}

func TestStartRouteExecution_draft_rejected(t *testing.T) {
	uc := NewStartRouteExecutionUseCase()
	in := RouteOperabilityInput{
		Exists:            true,
		Status:            "draft",
		OperationalStatus: "active",
		ApprovalStatus:    "approved",
		ClientStatus:      "active",
	}
	err := uc.Execute(in)
	var coded *rexecd.CodedError
	if !errors.As(err, &coded) {
		t.Fatalf("expected CodedError, got %v", err)
	}
	if coded.Code != rexecd.ErrCodeRouteNotOperable || coded.Message != "route not operable: not_published" {
		t.Fatalf("coded error: %#v", coded)
	}
}

func TestStartRouteExecution_clientInactive_rejected(t *testing.T) {
	uc := NewStartRouteExecutionUseCase()
	in := RouteOperabilityInput{
		Exists:            true,
		Status:            "published",
		OperationalStatus: "active",
		ApprovalStatus:    "approved",
		ClientStatus:      "inactive",
	}
	err := uc.Execute(in)
	var coded *rexecd.CodedError
	if !errors.As(err, &coded) {
		t.Fatalf("expected CodedError, got %v", err)
	}
	if coded.Code != rexecd.ErrCodeRouteNotOperable || coded.Message != "route not operable: client_inactive" {
		t.Fatalf("coded error: %#v", coded)
	}
}

func TestStartRouteExecution_missingRoute_notFound(t *testing.T) {
	uc := NewStartRouteExecutionUseCase()
	err := uc.Execute(RouteOperabilityInput{})
	var coded *rexecd.CodedError
	if !errors.As(err, &coded) {
		t.Fatalf("expected CodedError, got %v", err)
	}
	if coded.Code != rexecd.ErrCodeRouteNotFound {
		t.Fatalf("code=%q", coded.Code)
	}
}
