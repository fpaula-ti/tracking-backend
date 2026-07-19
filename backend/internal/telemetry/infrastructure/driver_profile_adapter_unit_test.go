package infrastructure

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
	tdomain "github.com/FlavioVilaca/tracking/internal/telemetry/domain"
)

type driverReaderStub struct {
	driver *rexecd.DriverBrief
	err    error
}

func (s driverReaderStub) GetByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
	return nil, errors.New("not implemented")
}

func (s driverReaderStub) GetByUserID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
	return s.driver, s.err
}

func TestDriverProfileAdapter_nilInner(t *testing.T) {
	t.Parallel()
	ad := NewDriverProfileAdapter(nil)
	_, err := ad.GetByUserID(context.Background(), uuid.New(), uuid.New())
	require.ErrorIs(t, err, tdomain.ErrDriverProfileNotLinked)
}

func TestDriverProfileAdapter_noRows(t *testing.T) {
	t.Parallel()
	ad := NewDriverProfileAdapter(driverReaderStub{err: pgx.ErrNoRows})
	_, err := ad.GetByUserID(context.Background(), uuid.New(), uuid.New())
	require.ErrorIs(t, err, tdomain.ErrDriverProfileNotLinked)
}

func TestDriverProfileAdapter_nilDriver(t *testing.T) {
	t.Parallel()
	ad := NewDriverProfileAdapter(driverReaderStub{driver: nil})
	_, err := ad.GetByUserID(context.Background(), uuid.New(), uuid.New())
	require.ErrorIs(t, err, tdomain.ErrDriverProfileNotLinked)
}

func TestDriverProfileAdapter_propagateError(t *testing.T) {
	t.Parallel()
	want := errors.New("db down")
	ad := NewDriverProfileAdapter(driverReaderStub{err: want})
	_, err := ad.GetByUserID(context.Background(), uuid.New(), uuid.New())
	require.ErrorIs(t, err, want)
}

func TestDriverProfileAdapter_ok(t *testing.T) {
	t.Parallel()
	did := uuid.New()
	ad := NewDriverProfileAdapter(driverReaderStub{driver: &rexecd.DriverBrief{ID: did}})
	prof, err := ad.GetByUserID(context.Background(), uuid.New(), uuid.New())
	require.NoError(t, err)
	require.Equal(t, did, prof.ID)
}
