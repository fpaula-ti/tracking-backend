package handler

import (
	"time"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
)

func toDriverResponse(d *domain.Driver, activeRouteCount int) map[string]any {
	if d == nil {
		return nil
	}
	return map[string]any{
		"id":                 d.ID.String(),
		"tenant_id":          d.TenantID.String(),
		"user_id":            d.UserID.String(),
		"name":               d.Name,
		"document":           d.Document,
		"email":              d.Email,
		"phone":              d.Phone,
		"status":             string(d.Status),
		"active_route_count": activeRouteCount,
		"created_at":         d.CreatedAt.UTC().Format(time.RFC3339Nano),
		"updated_at":         d.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}
