package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

type journeyRepoMem struct {
	active *rexecd.DriverJourney
}

func (j *journeyRepoMem) InsertJourney(context.Context, *rexecd.DriverJourney) error {
	panic("unimplemented")
}
func (j *journeyRepoMem) GetJourneyByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	panic("unimplemented")
}
func (j *journeyRepoMem) GetActiveForDriver(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverJourney, error) {
	return j.active, nil
}
func (j *journeyRepoMem) GetByDriverAndDate(context.Context, uuid.UUID, uuid.UUID, time.Time) (*rexecd.DriverJourney, error) {
	panic("unimplemented")
}
func (j *journeyRepoMem) Close(context.Context, uuid.UUID, uuid.UUID, time.Time, *float64, *float64) (*rexecd.DriverJourney, error) {
	panic("unimplemented")
}
func (j *journeyRepoMem) HasInProgressExecutions(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("unimplemented")
}

func TestGetActiveJourneyUseCase_Execute(t *testing.T) {
	t.Parallel()
	jid := uuid.New()
	want := rexecd.DriverJourney{ID: jid, Status: rexecd.JourneyActive}
	jr := &journeyRepoMem{active: &want}
	out, err := NewGetActiveJourneyUseCase(jr).Execute(context.Background(), uuid.New(), uuid.New())
	require.NoError(t, err)
	require.Equal(t, jid, out.ID)
}
