package infrastructure

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/telemetryarchive/domain"
)

type mockEligibleRows struct {
	rows    []domain.EligibleDay
	idx     int
	scanErr error
	err     error
}

func (m *mockEligibleRows) Next() bool {
	if m.idx >= len(m.rows) {
		return false
	}
	m.idx++
	return true
}

func (m *mockEligibleRows) Scan(dest ...any) error {
	if m.scanErr != nil {
		return m.scanErr
	}
	row := m.rows[m.idx-1]
	*(dest[0].(*uuid.UUID)) = row.TenantID
	*(dest[1].(*time.Time)) = row.Day
	return nil
}

func (m *mockEligibleRows) Err() error {
	return m.err
}

func TestScanEligibleDays_happyPath(t *testing.T) {
	tenant := uuid.New()
	day := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	mock := &mockEligibleRows{
		rows: []domain.EligibleDay{{TenantID: tenant, Day: day}},
	}
	out, err := scanEligibleDays(mock)
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Equal(t, tenant, out[0].TenantID)
	require.Equal(t, day, out[0].Day)
}

func TestScanEligibleDays_scanError(t *testing.T) {
	mock := &mockEligibleRows{
		rows:    []domain.EligibleDay{{TenantID: uuid.New(), Day: time.Now().UTC()}},
		scanErr: errors.New("scan failed"),
	}
	_, err := scanEligibleDays(mock)
	require.Error(t, err)
}

func TestScanEligibleDays_rowsErr(t *testing.T) {
	mock := &mockEligibleRows{err: errors.New("cursor failed")}
	_, err := scanEligibleDays(mock)
	require.Error(t, err)
}
