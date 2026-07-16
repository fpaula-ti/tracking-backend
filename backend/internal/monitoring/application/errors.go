package application

import "errors"

var (
	ErrInvalidOperationalDate = errors.New("invalid operational_date")
	ErrUseCaseMisconfigured   = errors.New("monitoring use case misconfigured")
	ErrRouteNotFoundForTenant = errors.New("route not found for tenant")
)
