package domain

import (
	"time"

	"github.com/google/uuid"
)

// RouteChangeParams holds template inputs for operational route change pushes.
type RouteChangeParams struct {
	EffectiveDate    time.Time
	RouteName        string
	ETATime          *time.Time
	RouteExecutionID *uuid.UUID
}

const MaxMulticastBatchSize = 500
