package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

type tenantStatusStub struct {
	status string
	err    error
}

func (s tenantStatusStub) GetTenantStatus(context.Context, uuid.UUID) (string, error) {
	return s.status, s.err
}

func TestEnsureTenantActive_nilReader_NoOp(t *testing.T) {
	t.Parallel()
	err := ensureTenantActive(context.Background(), uuid.New(), nil)
	require.NoError(t, err)
}

func TestEnsureTenantActive_suspended(t *testing.T) {
	t.Parallel()
	err := ensureTenantActive(context.Background(), uuid.New(), tenantStatusStub{status: "suspended"})
	var coded *rexecd.CodedError
	require.ErrorAs(t, err, &coded)
	require.Equal(t, rexecd.ErrCodeTenantSuspended, coded.Code)
}

func TestOperationalDateUTC_andDatesEqualUTC(t *testing.T) {
	t.Parallel()
	ref := time.Date(2026, 5, 12, 23, 0, 0, 0, time.UTC)
	day, err := operationalDateUTC(ref, "America/Sao_Paulo")
	require.NoError(t, err)
	// UTC-03 => still 2026-05-12 locally
	exp := time.Date(2026, 5, 12, 0, 0, 0, 0, time.UTC)
	require.True(t, datesEqualUTC(day, exp))

	a := time.Date(2026, 1, 1, 23, 0, 0, 0, time.UTC)
	b := time.Date(2026, 1, 2, 1, 0, 0, 0, time.UTC)
	require.False(t, datesEqualUTC(a, b))
}

func TestParseExecutionStatus(t *testing.T) {
	t.Parallel()
	st, err := ParseExecutionStatus("")
	require.NoError(t, err)
	require.Nil(t, st)

	st2, err := ParseExecutionStatus("planned")
	require.NoError(t, err)
	require.NotNil(t, st2)
	require.Equal(t, rexecd.ExecPlanned, *st2)

	_, err = ParseExecutionStatus("nope")
	require.Error(t, err)
}
