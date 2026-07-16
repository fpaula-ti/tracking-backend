package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

func ensureTenantActive(ctx context.Context, tenantID uuid.UUID, r rexecd.TenantStatusReader) error {
	if r == nil {
		return nil
	}
	status, err := r.GetTenantStatus(ctx, tenantID)
	if err != nil {
		return err
	}
	if status != "active" {
		return rexecd.TenantSuspendedError()
	}
	return nil
}

func operationalDateUTC(ref time.Time, tzName string) (time.Time, error) {
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		return time.Time{}, err
	}
	local := ref.In(loc)
	y, m, d := local.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC), nil
}

func datesEqualUTC(a, b time.Time) bool {
	au := a.UTC()
	bu := b.UTC()
	ay, am, ad := au.Date()
	by, bm, bd := bu.Date()
	return ay == by && am == bm && ad == bd
}
