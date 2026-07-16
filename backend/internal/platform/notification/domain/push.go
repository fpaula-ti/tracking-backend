package domain

import (
	"time"

	"github.com/google/uuid"
)

// RouteChangeParams holds template inputs for simulation-style route change pushes (RN-14.12, RN-21.13).
type RouteChangeParams struct {
	EffectiveDate    time.Time
	RouteName        string
	ETATime          *time.Time
	RouteExecutionID *uuid.UUID
}

const MaxMulticastBatchSize = 500
