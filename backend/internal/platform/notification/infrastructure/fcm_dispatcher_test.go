package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"firebase.google.com/go/v4/messaging"
	"github.com/google/uuid"

	identitydomain "github.com/FlavioVilaca/tracking/internal/identity/domain"
	notifdomain "github.com/FlavioVilaca/tracking/internal/platform/notification/domain"
)

type mockMessaging struct {
	calls []messaging.MulticastMessage
	err   error
}

func (m *mockMessaging) SendEachForMulticast(_ context.Context, message *messaging.MulticastMessage) (*messaging.BatchResponse, error) {
	m.calls = append(m.calls, *message)
	if m.err != nil {
		return nil, m.err
	}
	return &messaging.BatchResponse{}, nil
}

type mockTokens struct {
	driver    map[uuid.UUID][]string
	passenger map[uuid.UUID][]string
	driverErr error
	passErr   error
}

func (m *mockTokens) UpsertDriverToken(context.Context, *identitydomain.DeviceToken) error { return nil }
func (m *mockTokens) UpsertPassengerToken(context.Context, *identitydomain.DeviceToken) error {
	return nil
}

func (m *mockTokens) ListDriverFCMTokensByUser(_ context.Context, _, userID uuid.UUID) ([]string, error) {
	if m.driverErr != nil {
		return nil, m.driverErr
	}
	return m.driver[userID], nil
}

func (m *mockTokens) ListPassengerFCMTokensByUser(_ context.Context, _, userID uuid.UUID) ([]string, error) {
	if m.passErr != nil {
		return nil, m.passErr
	}
	return m.passenger[userID], nil
}

type mockDriverLookup struct {
	userID uuid.UUID
	err    error
}

func (m *mockDriverLookup) DriverUserID(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, error) {
	if m.err != nil {
		return uuid.Nil, m.err
	}
	return m.userID, nil
}

func TestNewFCMPushDispatcherFromCredentials_emptyPath(t *testing.T) {
	t.Parallel()
	_, err := NewFCMPushDispatcherFromCredentials(context.Background(), "", nil, nil)
	if err == nil {
		t.Fatal("expected error for empty credentials path")
	}
}

func TestFCMPushDispatcher_nilReceiver(t *testing.T) {
	t.Parallel()
	var d *FCMPushDispatcher
	if err := d.SendRouteAssignToDriver(context.Background(), uuid.New(), uuid.New(), uuid.New()); err != nil {
		t.Fatal(err)
	}
	if err := d.SendRouteChangeToDrivers(context.Background(), uuid.New(), nil, notifdomain.RouteChangeParams{}); err != nil {
		t.Fatal(err)
	}
}

func TestFCMPushDispatcher_SendRouteChangeToDrivers(t *testing.T) {
	t.Parallel()
	userID := uuid.New()
	msg := &mockMessaging{}
	d := NewFCMPushDispatcher(FCMPushDispatcherConfig{
		MessagingClient: msg,
		Tokens: &mockTokens{
			driver: map[uuid.UUID][]string{userID: {"tok-driver-2"}},
		},
	})
	err := d.SendRouteChangeToDrivers(context.Background(), uuid.New(), []uuid.UUID{userID}, notifdomain.RouteChangeParams{
		EffectiveDate: mustDate(t, "2026-04-14"),
		RouteName:     "Norte",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.calls) != 1 {
		t.Fatalf("expected 1 multicast, got %d", len(msg.calls))
	}
}

func TestFCMPushDispatcher_SendRouteChangeToDrivers_deduplicatesTokens(t *testing.T) {
	t.Parallel()
	u1, u2 := uuid.New(), uuid.New()
	msg := &mockMessaging{}
	d := NewFCMPushDispatcher(FCMPushDispatcherConfig{
		MessagingClient: msg,
		Tokens: &mockTokens{
			driver: map[uuid.UUID][]string{
				u1: {"same-token", "dup"},
				u2: {"same-token"},
			},
		},
	})
	err := d.SendRouteChangeToDrivers(context.Background(), uuid.New(), []uuid.UUID{u1, u2, uuid.Nil}, notifdomain.RouteChangeParams{
		EffectiveDate: mustDate(t, "2026-04-14"),
		RouteName:     "Norte",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.calls) != 1 || len(msg.calls[0].Tokens) != 2 {
		t.Fatalf("expected 2 unique tokens, got %v", msg.calls[0].Tokens)
	}
}

func TestFCMPushDispatcher_SendRouteChangeToDrivers_noTokens(t *testing.T) {
	t.Parallel()
	msg := &mockMessaging{}
	d := NewFCMPushDispatcher(FCMPushDispatcherConfig{
		MessagingClient: msg,
		Tokens:          &mockTokens{driver: map[uuid.UUID][]string{}},
	})
	if err := d.SendRouteChangeToDrivers(context.Background(), uuid.New(), []uuid.UUID{uuid.New()}, notifdomain.RouteChangeParams{}); err != nil {
		t.Fatal(err)
	}
	if len(msg.calls) != 0 {
		t.Fatal("expected no multicast when no tokens")
	}
}

func TestFCMPushDispatcher_SendRouteChangeToDrivers_tokenRepoError(t *testing.T) {
	t.Parallel()
	d := NewFCMPushDispatcher(FCMPushDispatcherConfig{
		MessagingClient: &mockMessaging{},
		Tokens:          &mockTokens{driverErr: errors.New("db down")},
	})
	err := d.SendRouteChangeToDrivers(context.Background(), uuid.New(), []uuid.UUID{uuid.New()}, notifdomain.RouteChangeParams{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestFCMPushDispatcher_multicast_batchesOver500(t *testing.T) {
	t.Parallel()
	userID := uuid.New()
	tokens := make([]string, 501)
	for i := range tokens {
		tokens[i] = fmt.Sprintf("tok-%d", i)
	}
	msg := &mockMessaging{}
	d := NewFCMPushDispatcher(FCMPushDispatcherConfig{
		MessagingClient: msg,
		Tokens: &mockTokens{
			driver: map[uuid.UUID][]string{userID: tokens},
		},
	})
	if err := d.SendRouteChangeToDrivers(context.Background(), uuid.New(), []uuid.UUID{userID}, notifdomain.RouteChangeParams{
		EffectiveDate: mustDate(t, "2026-04-14"),
		RouteName:     "Batch",
	}); err != nil {
		t.Fatal(err)
	}
	if len(msg.calls) != 2 {
		t.Fatalf("expected 2 batches, got %d", len(msg.calls))
	}
}

func TestFCMPushDispatcher_multicast_sendError(t *testing.T) {
	t.Parallel()
	userID := uuid.New()
	sendErr := errors.New("fcm unavailable")
	msg := &mockMessaging{err: sendErr}
	d := NewFCMPushDispatcher(FCMPushDispatcherConfig{
		MessagingClient: msg,
		Tokens: &mockTokens{
			driver: map[uuid.UUID][]string{userID: {"tok"}},
		},
	})
	err := d.SendRouteChangeToDrivers(context.Background(), uuid.New(), []uuid.UUID{userID}, notifdomain.RouteChangeParams{
		EffectiveDate: mustDate(t, "2026-04-14"),
	})
	if !errors.Is(err, sendErr) {
		t.Fatalf("expected send error, got %v", err)
	}
}

func TestFCMPushDispatcher_SendRouteChangeToPassengers(t *testing.T) {
	t.Parallel()
	userID := uuid.New()
	msg := &mockMessaging{}
	d := NewFCMPushDispatcher(FCMPushDispatcherConfig{
		MessagingClient: msg,
		Tokens: &mockTokens{
			passenger: map[uuid.UUID][]string{userID: {"tok-passenger"}},
		},
	})
	err := d.SendRouteChangeToPassengers(context.Background(), uuid.New(), []uuid.UUID{userID}, notifdomain.RouteChangeParams{
		EffectiveDate: mustDate(t, "2026-04-14"),
		RouteName:     "Centro",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.calls) != 1 {
		t.Fatalf("expected 1 multicast, got %d", len(msg.calls))
	}
	if msg.calls[0].Data["route_update_message"] == "" {
		t.Fatal("expected route_update_message in payload")
	}
}

func TestFCMPushDispatcher_SendRouteChangeToPassengers_tokenRepoError(t *testing.T) {
	t.Parallel()
	d := NewFCMPushDispatcher(FCMPushDispatcherConfig{
		MessagingClient: &mockMessaging{},
		Tokens:          &mockTokens{passErr: errors.New("db down")},
	})
	err := d.SendRouteChangeToPassengers(context.Background(), uuid.New(), []uuid.UUID{uuid.New()}, notifdomain.RouteChangeParams{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestFCMPushDispatcher_SendRouteAssignToDriver(t *testing.T) {
	t.Parallel()
	userID := uuid.New()
	execID := uuid.New()
	msg := &mockMessaging{}
	d := NewFCMPushDispatcher(FCMPushDispatcherConfig{
		MessagingClient: msg,
		Tokens: &mockTokens{
			driver: map[uuid.UUID][]string{userID: {"tok-driver"}},
		},
		Drivers: &mockDriverLookup{userID: userID},
	})
	err := d.SendRouteAssignToDriver(context.Background(), uuid.New(), uuid.New(), execID)
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.calls) != 1 {
		t.Fatalf("expected 1 multicast, got %d", len(msg.calls))
	}
	if msg.calls[0].Data["route_execution_id"] != execID.String() {
		t.Fatalf("unexpected execution id %q", msg.calls[0].Data["route_execution_id"])
	}
}

func TestFCMPushDispatcher_SendRouteAssignToDriver_noDriverLookup(t *testing.T) {
	t.Parallel()
	msg := &mockMessaging{}
	d := NewFCMPushDispatcher(FCMPushDispatcherConfig{
		MessagingClient: msg,
		Tokens:          &mockTokens{},
	})
	if err := d.SendRouteAssignToDriver(context.Background(), uuid.New(), uuid.New(), uuid.New()); err != nil {
		t.Fatal(err)
	}
	if len(msg.calls) != 0 {
		t.Fatal("expected no send without driver lookup")
	}
}

func TestFCMPushDispatcher_SendRouteAssignToDriver_nilUser(t *testing.T) {
	t.Parallel()
	msg := &mockMessaging{}
	d := NewFCMPushDispatcher(FCMPushDispatcherConfig{
		MessagingClient: msg,
		Tokens:          &mockTokens{},
		Drivers:         &mockDriverLookup{userID: uuid.Nil},
	})
	if err := d.SendRouteAssignToDriver(context.Background(), uuid.New(), uuid.New(), uuid.New()); err != nil {
		t.Fatal(err)
	}
	if len(msg.calls) != 0 {
		t.Fatal("expected no send when user id nil")
	}
}

func TestFCMPushDispatcher_SendRouteAssignToDriver_lookupError(t *testing.T) {
	t.Parallel()
	lookupErr := errors.New("driver missing")
	d := NewFCMPushDispatcher(FCMPushDispatcherConfig{
		MessagingClient: &mockMessaging{},
		Tokens:          &mockTokens{},
		Drivers:         &mockDriverLookup{err: lookupErr},
	})
	err := d.SendRouteAssignToDriver(context.Background(), uuid.New(), uuid.New(), uuid.New())
	if !errors.Is(err, lookupErr) {
		t.Fatalf("expected lookup error, got %v", err)
	}
}

func TestFCMPushDispatcher_nilMessagingOrTokens(t *testing.T) {
	t.Parallel()
	d := NewFCMPushDispatcher(FCMPushDispatcherConfig{})
	if err := d.SendRouteChangeToDrivers(context.Background(), uuid.New(), []uuid.UUID{uuid.New()}, notifdomain.RouteChangeParams{}); err != nil {
		t.Fatal(err)
	}
}

func mustDate(t *testing.T, s string) time.Time {
	t.Helper()
	parsed, err := time.Parse("2006-01-02", s)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
