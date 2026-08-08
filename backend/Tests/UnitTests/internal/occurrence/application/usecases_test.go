package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/occurrence/application"
	"github.com/FlavioVilaca/tracking/internal/occurrence/domain"
)

type memOccRepo struct {
	occurrences map[uuid.UUID]*domain.Occurrence
	evidences   []domain.OccurrenceEvidence
	count       int64
	createErr   error
	getErr      error
	updateErr   error
	statusErr   error
	closeErr    error
	evidenceErr error
}

func newMemRepo() *memOccRepo {
	return &memOccRepo{occurrences: map[uuid.UUID]*domain.Occurrence{}}
}

func (m *memOccRepo) Create(_ context.Context, o *domain.Occurrence) error {
	if m.createErr != nil {
		return m.createErr
	}
	cp := *o
	m.occurrences[o.ID] = &cp
	return nil
}

func (m *memOccRepo) GetByID(_ context.Context, tenantID, id uuid.UUID) (*domain.Occurrence, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	o, ok := m.occurrences[id]
	if !ok || o.TenantID != tenantID {
		return nil, domain.ErrOccurrenceNotFound
	}
	cp := *o
	return &cp, nil
}

func (m *memOccRepo) List(_ context.Context, tenantID uuid.UUID, _ domain.ListFilter) ([]domain.Occurrence, int64, error) {
	var out []domain.Occurrence
	for _, o := range m.occurrences {
		if o.TenantID == tenantID {
			out = append(out, *o)
		}
	}
	return out, int64(len(out)), nil
}

func (m *memOccRepo) UpdateOpen(_ context.Context, o *domain.Occurrence) error {
	if m.updateErr != nil {
		return m.updateErr
	}
	cp := *o
	m.occurrences[o.ID] = &cp
	return nil
}

func (m *memOccRepo) ChangeStatus(_ context.Context, tenantID, id uuid.UUID, to domain.Status, _ *string, _ uuid.UUID, _ time.Time) (*domain.Occurrence, error) {
	if m.statusErr != nil {
		return nil, m.statusErr
	}
	o, err := m.GetByID(context.Background(), tenantID, id)
	if err != nil {
		return nil, err
	}
	if !domain.CanTransition(o.Status, to) {
		return nil, domain.ErrInvalidTransition
	}
	o.Status = to
	err = m.UpdateOpen(context.Background(), o)
	return o, err
}

func (m *memOccRepo) Close(_ context.Context, tenantID, id uuid.UUID, finalReport string, _ uuid.UUID, closedAt time.Time) (*domain.Occurrence, error) {
	if m.closeErr != nil {
		return nil, m.closeErr
	}
	o, err := m.GetByID(context.Background(), tenantID, id)
	if err != nil {
		return nil, err
	}
	report := finalReport
	o.FinalReport = &report
	o.ClosedAt = &closedAt
	o.Status = domain.StatusClosed
	err = m.UpdateOpen(context.Background(), o)
	return o, err
}

func (m *memOccRepo) AddEvidence(_ context.Context, e *domain.OccurrenceEvidence) error {
	if m.evidenceErr != nil {
		return m.evidenceErr
	}
	m.evidences = append(m.evidences, *e)
	return nil
}

func (m *memOccRepo) ListEvidences(_ context.Context, tenantID, occurrenceID uuid.UUID) ([]domain.OccurrenceEvidence, error) {
	var out []domain.OccurrenceEvidence
	for _, e := range m.evidences {
		if e.TenantID == tenantID && e.OccurrenceID == occurrenceID {
			out = append(out, e)
		}
	}
	return out, nil
}

func (m *memOccRepo) CountByTenantYear(context.Context, uuid.UUID, int) (int64, error) {
	return m.count, nil
}

func TestCreateOccurrenceUseCase_Execute(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	uc := application.NewCreateOccurrenceUseCase(repo)
	tenantID := uuid.New()
	userID := uuid.New()
	out, err := uc.Execute(context.Background(), application.CreateOccurrenceInput{
		TenantID:    tenantID,
		UserID:      userID,
		Title:       "Atraso",
		Description: "Trânsito intenso",
		Severity:    domain.SeverityMedium,
		Category:    string(domain.CategoryDelay),
		ReportedAt:  time.Now().UTC(),
	})
	require.NoError(t, err)
	require.Equal(t, domain.StatusOpen, out.Status)
	require.Contains(t, out.Code, "OC-")
}

func TestCreateOccurrenceUseCase_InvalidSeverity(t *testing.T) {
	t.Parallel()
	uc := application.NewCreateOccurrenceUseCase(newMemRepo())
	_, err := uc.Execute(context.Background(), application.CreateOccurrenceInput{
		TenantID:   uuid.New(),
		UserID:     uuid.New(),
		Severity:   domain.Severity("x"),
		Category:   string(domain.CategoryDelay),
		ReportedAt: time.Now().UTC(),
	})
	require.ErrorIs(t, err, domain.ErrInvalidOccurrenceLevel)
}

func TestUpdateOccurrenceUseCase_NotOpen(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	id := uuid.New()
	tenantID := uuid.New()
	repo.occurrences[id] = &domain.Occurrence{ID: id, TenantID: tenantID, Status: domain.StatusInProgress}
	uc := application.NewUpdateOccurrenceUseCase(repo)
	_, err := uc.Execute(context.Background(), application.UpdateOccurrenceInput{
		TenantID: tenantID,
		UserID:   uuid.New(),
		ID:       id,
		Title:    "Novo",
	})
	require.ErrorIs(t, err, domain.ErrOccurrenceNotOpen)
}

func TestChangeStatusUseCase_InvalidStatus(t *testing.T) {
	t.Parallel()
	uc := application.NewChangeStatusUseCase(newMemRepo())
	_, err := uc.Execute(context.Background(), application.ChangeStatusInput{
		TenantID: uuid.New(),
		UserID:   uuid.New(),
		ID:       uuid.New(),
		Status:   domain.Status("bad"),
	})
	require.ErrorIs(t, err, domain.ErrInvalidOccurrenceStatus)
}

func TestCloseOccurrenceUseCase_FinalReportRequired(t *testing.T) {
	t.Parallel()
	uc := application.NewCloseOccurrenceUseCase(newMemRepo())
	_, err := uc.Execute(context.Background(), uuid.New(), uuid.New(), uuid.New(), "  ")
	require.ErrorIs(t, err, domain.ErrFinalReportRequired)
}

func TestEvidenceUseCase_AddAndList(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	uc := application.NewEvidenceUseCase(repo)
	tenantID := uuid.New()
	occID := uuid.New()
	ev, err := uc.Add(context.Background(), application.AddEvidenceInput{
		TenantID:     tenantID,
		UserID:       uuid.New(),
		OccurrenceID: occID,
		Kind:         "image",
		Title:        "Foto",
	})
	require.NoError(t, err)
	require.NotNil(t, ev)
	list, err := uc.List(context.Background(), tenantID, occID)
	require.NoError(t, err)
	require.Len(t, list, 1)
}

func TestReadOccurrenceUseCase_List(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	tenantID := uuid.New()
	repo.occurrences[uuid.New()] = &domain.Occurrence{ID: uuid.New(), TenantID: tenantID, Status: domain.StatusOpen}
	uc := application.NewReadOccurrenceUseCase(repo)
	rows, total, err := uc.List(context.Background(), tenantID, domain.ListFilter{Page: 1, PerPage: 25})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, rows, 1)
}

func TestUpdateOccurrenceUseCase_Success(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	id := uuid.New()
	tenantID := uuid.New()
	repo.occurrences[id] = &domain.Occurrence{ID: id, TenantID: tenantID, Status: domain.StatusOpen, Category: domain.CategoryDelay}
	uc := application.NewUpdateOccurrenceUseCase(repo)
	out, err := uc.Execute(context.Background(), application.UpdateOccurrenceInput{
		TenantID: tenantID, UserID: uuid.New(), ID: id, Title: "Novo título", Category: string(domain.CategoryPolice),
	})
	require.NoError(t, err)
	require.Equal(t, "Novo título", out.Title)
}

func TestChangeStatusUseCase_Success(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	id := uuid.New()
	tenantID := uuid.New()
	repo.occurrences[id] = &domain.Occurrence{ID: id, TenantID: tenantID, Status: domain.StatusOpen}
	uc := application.NewChangeStatusUseCase(repo)
	out, err := uc.Execute(context.Background(), application.ChangeStatusInput{
		TenantID: tenantID, UserID: uuid.New(), ID: id, Status: domain.StatusInProgress,
	})
	require.NoError(t, err)
	require.Equal(t, domain.StatusInProgress, out.Status)
}

func TestCloseOccurrenceUseCase_Success(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	id := uuid.New()
	tenantID := uuid.New()
	repo.occurrences[id] = &domain.Occurrence{ID: id, TenantID: tenantID, Status: domain.StatusOpen}
	uc := application.NewCloseOccurrenceUseCase(repo)
	out, err := uc.Execute(context.Background(), tenantID, uuid.New(), id, "Relatório final")
	require.NoError(t, err)
	require.Equal(t, domain.StatusClosed, out.Status)
}

func TestCreateOccurrenceUseCase_RepoError(t *testing.T) {
	t.Parallel()
	repo := newMemRepo()
	repo.createErr = errors.New("db")
	uc := application.NewCreateOccurrenceUseCase(repo)
	_, err := uc.Execute(context.Background(), application.CreateOccurrenceInput{
		TenantID:    uuid.New(),
		UserID:      uuid.New(),
		Title:       "X",
		Description: "Y",
		Severity:    domain.SeverityLow,
		Category:    string(domain.CategoryPolice),
		ReportedAt:  time.Now().UTC(),
	})
	require.Error(t, err)
}
