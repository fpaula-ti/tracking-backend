package infrastructure

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	rexecd "github.com/FlavioVilaca/tracking/internal/routeexecution/domain"
)

type stubDriverReader struct {
	brief *rexecd.DriverBrief
	err   error
}

func (s *stubDriverReader) GetByID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.brief, nil
}

func (s *stubDriverReader) GetByUserID(context.Context, uuid.UUID, uuid.UUID) (*rexecd.DriverBrief, error) {
	return nil, errors.New("not used")
}

func TestDriverUserLookupAdapter_DriverUserID(t *testing.T) {
	t.Parallel()
	userID := uuid.New()
	adapter := &DriverUserLookupAdapter{
		Reader: &stubDriverReader{brief: &rexecd.DriverBrief{UserID: userID}},
	}
	got, err := adapter.DriverUserID(context.Background(), uuid.New(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if got != userID {
		t.Fatalf("got %v want %v", got, userID)
	}
}

func TestDriverUserLookupAdapter_DriverUserID_nilBrief(t *testing.T) {
	t.Parallel()
	adapter := &DriverUserLookupAdapter{Reader: &stubDriverReader{}}
	got, err := adapter.DriverUserID(context.Background(), uuid.New(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if got != uuid.Nil {
		t.Fatalf("got %v", got)
	}
}

func TestDriverUserLookupAdapter_DriverUserID_error(t *testing.T) {
	t.Parallel()
	wantErr := errors.New("missing")
	adapter := &DriverUserLookupAdapter{Reader: &stubDriverReader{err: wantErr}}
	_, err := adapter.DriverUserID(context.Background(), uuid.New(), uuid.New())
	if !errors.Is(err, wantErr) {
		t.Fatalf("got %v", err)
	}
}

func TestDriverUserLookupAdapter_nilAdapter(t *testing.T) {
	t.Parallel()
	var adapter *DriverUserLookupAdapter
	got, err := adapter.DriverUserID(context.Background(), uuid.New(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if got != uuid.Nil {
		t.Fatal("expected nil user")
	}
}
