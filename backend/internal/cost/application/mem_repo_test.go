package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	costd "github.com/FlavioVilaca/tracking/internal/cost/domain"
)

// memRepo is an in-memory fake for unit tests (same package as use cases).
type memRepo struct {
	lastOdo map[uuid.UUID]float64
	events  []costd.CostEvent
}

func newMemRepo() *memRepo {
	return &memRepo{lastOdo: make(map[uuid.UUID]float64)}
}

func (m *memRepo) InsertOrGet(_ context.Context, e costd.CostEvent) (costd.CostEvent, bool, error) {
	for i := range m.events {
		x := &m.events[i]
		if x.TenantID == e.TenantID && x.ClientEventID == e.ClientEventID {
			return *x, false, nil
		}
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Unix(1, 0).UTC()
	}
	m.events = append(m.events, e)
	return e, true, nil
}

func (m *memRepo) GetByID(_ context.Context, tenantID, id uuid.UUID) (costd.CostEvent, error) {
	for _, x := range m.events {
		if x.TenantID == tenantID && x.ID == id {
			return x, nil
		}
	}
	return costd.CostEvent{}, costd.ErrCostEventNotFound
}

func (m *memRepo) GetLastFuelOdometerKm(_ context.Context, _ uuid.UUID, vehicleID uuid.UUID) (*float64, error) {
	if v, ok := m.lastOdo[vehicleID]; ok {
		return ptrFloat(v), nil
	}
	return nil, nil
}

func (m *memRepo) List(_ context.Context, tenantID uuid.UUID, f costd.ListFilter) ([]costd.CostEvent, int64, error) {
	var out []costd.CostEvent
	for _, x := range m.events {
		if x.TenantID != tenantID {
			continue
		}
		if f.VehicleID != nil && x.VehicleID != *f.VehicleID {
			continue
		}
		if f.EventType != nil && x.EventType != *f.EventType {
			continue
		}
		out = append(out, x)
	}
	total := int64(len(out))
	page := f.Page
	if page < 1 {
		page = 1
	}
	per := f.PerPage
	if per < 1 {
		per = 50
	}
	start := (page - 1) * per
	if start > len(out) {
		return nil, total, nil
	}
	end := start + per
	if end > len(out) {
		end = len(out)
	}
	return out[start:end], total, nil
}

func ptrFloat(v float64) *float64 { return &v }
