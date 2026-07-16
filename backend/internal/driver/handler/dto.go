package handler

import (
	"time"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
)

func toDriverResponse(d *domain.Driver, activeRouteCount int, today time.Time) map[string]any {
	if d == nil {
		return nil
	}
	var cnhExpiry *string
	if d.CNHExpiry != nil {
		s := d.CNHExpiry.Format("2006-01-02")
		cnhExpiry = &s
	}
	cnhStatus := domain.ResolveCNHStatus(d.CNHExpiry, today)
	cnhExpired := cnhStatus == domain.CNHStatusExpired
	cnhDaysUntil := domain.DaysUntilCNHExpiry(d.CNHExpiry, today)
	hasBase := d.BaseLat != nil && d.BaseLng != nil

	m := map[string]any{
		"id":                   d.ID.String(),
		"tenant_id":            d.TenantID.String(),
		"user_id":              d.UserID.String(),
		"name":                 d.Name,
		"document":             d.Document,
		"cnh_number":           d.CNHNumber,
		"cnh_expiry":           cnhExpiry,
		"cnh_expired":          cnhExpired,
		"cnh_status":           string(cnhStatus),
		"cnh_days_until_expiry": cnhDaysUntil,
		"email":                d.Email,
		"phone":                d.Phone,
		"address_street":       d.AddressStreet,
		"address_number":       d.AddressNumber,
		"address_neighborhood": d.AddressNeighborhood,
		"address_city":         d.AddressCity,
		"address_state":        d.AddressState,
		"base_lat":             d.BaseLat,
		"base_lng":             d.BaseLng,
		"status":               string(d.Status),
		"has_base_address":     hasBase,
		"active_route_count":   activeRouteCount,
		"notes":                d.Notes,
		"created_at":           d.CreatedAt.UTC().Format(time.RFC3339Nano),
		"updated_at":           d.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	return m
}

func toMonthlyCostResponse(c *domain.DriverMonthlyCost) map[string]any {
	if c == nil {
		return nil
	}
	out := map[string]any{
		"id":         c.ID.String(),
		"tenant_id":  c.TenantID.String(),
		"driver_id":  c.DriverID.String(),
		"year_month": c.YearMonth,
		"amount":     c.Amount,
		"created_by": c.CreatedBy.String(),
		"created_at": c.CreatedAt.UTC().Format(time.RFC3339Nano),
		"superseded": c.SupersededByID != nil,
	}
	if c.Notes != nil {
		out["notes"] = *c.Notes
	} else {
		out["notes"] = nil
	}
	if c.SupersededByID != nil {
		out["superseded_by_id"] = c.SupersededByID.String()
	} else {
		out["superseded_by_id"] = nil
	}
	return out
}
