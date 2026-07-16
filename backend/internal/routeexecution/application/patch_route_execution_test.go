package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

type patchExecRepoStub struct {
	byID        *rexecd.RouteExecution
	patchResult *rexecd.RouteExecution
	assignOut   *rexecd.RouteExecution
}

func (s *patchExecRepoStub) InsertExecution(context.Context, *rexecd.RouteExecution) error {
	panic("unimplemented")
}
func (s *patchExecRepoStub) GetByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	return s.byID, nil
}
func (s *patchExecRepoStub) PatchExecution(context.Context, uuid.UUID, uuid.UUID, rexecd.RouteExecutionUpdate) (*rexecd.RouteExecution, error) {
	return s.patchResult, nil
}
func (s *patchExecRepoStub) UpdateAssignment(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, rexecd.RouteExecutionStatus) (*rexecd.RouteExecution, error) {
	return s.assignOut, nil
}
func (s *patchExecRepoStub) ListForDriverOperationalDate(context.Context, uuid.UUID, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	panic("unimplemented")
}
func (*patchExecRepoStub) ListOpenInterruptedContingencyForOperationalDate(context.Context, uuid.UUID, time.Time) ([]rexecd.RouteExecution, error) {
	panic("unimplemented")
}
func (s *patchExecRepoStub) ListAdmin(context.Context, rexecd.ExecutionListFilter) ([]rexecd.RouteExecution, int, error) {
	panic("unimplemented")
}
func (s *patchExecRepoStub) HasContinuationInFlight(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("unimplemented")
}
func (s *patchExecRepoStub) GetInProgressForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	panic("unimplemented")
}
func (s *patchExecRepoStub) GetLatestForJourney(context.Context, uuid.UUID, uuid.UUID) (*rexecd.RouteExecution, error) {
	panic("unimplemented")
}

type patchDriverRepoStub struct {
	brief *rexecd.DriverBrief
}

func (s patchDriverRepoStub) GetByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
	return s.brief, nil
}

func (s patchDriverRepoStub) GetByUserID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
	panic("unimplemented")
}

func TestPatchRouteExecution_CancelPlanned(t *testing.T) {
	t.Parallel()
	exID := uuid.New()
	org := rexecd.RouteExecution{ID: exID, Status: rexecd.ExecPlanned}
	r := &patchExecRepoStub{byID: &org, patchResult: &org}
	d := patchDriverRepoStub{brief: &rexecd.DriverBrief{ID: uuid.New(), Status: "active"}}
	uc := NewPatchRouteExecutionUseCase(r, d)
	cancel := rexecd.ExecCancelled
	out, err := uc.Execute(context.Background(), uuid.New(), exID, PatchRouteExecutionInput{Status: &cancel})
	if err != nil || out != r.patchResult {
		t.Fatalf("expected patched row, got out=%v err=%v", out, err)
	}
}

func TestPatchRouteExecution_AssignAfterContingency(t *testing.T) {
	t.Parallel()
	exID := uuid.New()
	assignDriver := uuid.New()
	org := rexecd.RouteExecution{ID: exID, Status: rexecd.ExecInterruptedContingency}
	assigned := org
	want := rexecd.ExecAwaitingDriver
	st := want
	r := &patchExecRepoStub{
		byID:      &org,
		assignOut: &assigned,
	}
	d := patchDriverRepoStub{brief: &rexecd.DriverBrief{ID: assignDriver, Status: "active"}}
	uc := NewPatchRouteExecutionUseCase(r, d)
	out, err := uc.Execute(context.Background(), uuid.New(), exID, PatchRouteExecutionInput{
		EffectiveDriverID: &assignDriver,
		Status:            &st,
	})
	if err != nil || out != r.assignOut {
		t.Fatalf("expected assignment, got out=%v err=%v", out, err)
	}
}

func TestPatchRouteExecution_rejectsCancelInProgress(t *testing.T) {
	t.Parallel()
	exID := uuid.New()
	org := rexecd.RouteExecution{ID: exID, Status: rexecd.ExecInProgress}
	r := &patchExecRepoStub{byID: &org}
	d := patchDriverRepoStub{brief: &rexecd.DriverBrief{ID: uuid.New(), Status: "active"}}
	uc := NewPatchRouteExecutionUseCase(r, d)
	cancel := rexecd.ExecCancelled
	_, err := uc.Execute(context.Background(), uuid.New(), exID, PatchRouteExecutionInput{Status: &cancel})
	var coded *rexecd.CodedError
	if !errors.As(err, &coded) || coded.Code != rexecd.ErrCodeInvalidStateTransition {
		t.Fatalf("expected invalid transition coded error, got %v", err)
	}
}
