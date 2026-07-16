// Package application contains use cases for route execution (module 09).
package application

import (
	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

// StartRouteExecutionUseCase validates preconditions before persisting or advancing a route execution.
type StartRouteExecutionUseCase struct{}

type RouteOperabilityInput struct {
	Exists            bool
	ApprovalStatus    string
	Status            string
	OperationalStatus string
	ClientStatus      string
}

// NewStartRouteExecutionUseCase constructs the use case.
func NewStartRouteExecutionUseCase() *StartRouteExecutionUseCase {
	return &StartRouteExecutionUseCase{}
}

// Execute returns module 09 errors for module 08 route preconditions.
func (StartRouteExecutionUseCase) Execute(in RouteOperabilityInput) error {
	if !in.Exists {
		return rexecd.RouteNotFoundError()
	}
	if in.ApprovalStatus != "approved" {
		return rexecd.RouteNotOperableError("awaiting_approval")
	}
	if in.Status != "published" {
		return rexecd.RouteNotOperableError("not_published")
	}
	if in.OperationalStatus != "active" {
		return rexecd.RouteNotOperableError("not_operationally_active")
	}
	if in.ClientStatus != "active" {
		return rexecd.RouteNotOperableError("client_inactive")
	}
	return nil
}
