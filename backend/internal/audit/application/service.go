package application

import (
	"context"
	"log/slog"
	"sync"

	auditdomain "github.com/FlavioVilaca/tracking/internal/audit/domain"
	"github.com/google/uuid"
)

// Service drains audit events asynchronously (skill module 20).
type Service struct {
	repo auditdomain.Repository
	ch   chan auditdomain.Event
	once sync.Once
	wg   sync.WaitGroup
}

func NewService(repo auditdomain.Repository, buffer int) *Service {
	if buffer <= 0 {
		buffer = 512
	}
	s := &Service{repo: repo, ch: make(chan auditdomain.Event, buffer)}
	return s
}

func (s *Service) startDrain() {
	if s == nil || s.repo == nil {
		return
	}
	s.once.Do(func() {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			for ev := range s.ch {
				ctx := context.Background()
				if _, err := s.insert(ctx, ev); err != nil {
					slog.Error("audit insert failed", "err", err, "entity_type", ev.EntityType, "action", ev.Action)
				}
			}
		}()
	})
}

// Close stops accepting new events and waits for the queue to drain.
func (s *Service) Close() {
	if s == nil {
		return
	}
	close(s.ch)
	s.wg.Wait()
}

func (s *Service) insert(ctx context.Context, ev auditdomain.Event) (uuid.UUID, error) {
	if s == nil || s.repo == nil {
		return uuid.Nil, nil
	}
	return s.repo.Insert(ctx, ev)
}

// Record enqueues an audit event (non-blocking; falls back to sync on full buffer).
func (s *Service) Record(ctx context.Context, ev auditdomain.Event) {
	if s == nil || s.repo == nil {
		return
	}
	ev.DiffJSON = MaskPIIInDiff(ev.DiffJSON)
	s.startDrain()
	select {
	case s.ch <- ev:
	default:
		if _, err := s.insert(ctx, ev); err != nil {
			slog.Error("audit sync fallback failed", "err", err)
		}
	}
}

// RecordSync inserts immediately (worker / RN-20.4 export).
func (s *Service) RecordSync(ctx context.Context, ev auditdomain.Event) (uuid.UUID, error) {
	if s == nil || s.repo == nil {
		return uuid.Nil, nil
	}
	ev.DiffJSON = MaskPIIInDiff(ev.DiffJSON)
	return s.insert(ctx, ev)
}
