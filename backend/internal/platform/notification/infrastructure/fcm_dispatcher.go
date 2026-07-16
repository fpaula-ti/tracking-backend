package infrastructure

import (
	"context"
	"errors"
	"log/slog"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"github.com/google/uuid"
	"google.golang.org/api/option"

	identitydomain "github.com/FlavioVilaca/tracking/internal/identity/domain"
	notifapp "github.com/FlavioVilaca/tracking/internal/platform/notification/application"
	notifdomain "github.com/FlavioVilaca/tracking/internal/platform/notification/domain"
)

// FCMPushDispatcher sends push notifications via Firebase Cloud Messaging.
type FCMPushDispatcher struct {
	msg     MessagingClient
	tokens  identitydomain.DeviceTokenRepository
	drivers notifapp.DriverUserLookup
}

// FCMPushDispatcherConfig wires dependencies for a real FCM dispatcher.
type FCMPushDispatcherConfig struct {
	MessagingClient MessagingClient
	Tokens          identitydomain.DeviceTokenRepository
	Drivers         notifapp.DriverUserLookup
}

// NewFCMPushDispatcherFromCredentials builds a dispatcher using a Firebase service account JSON file path.
func NewFCMPushDispatcherFromCredentials(ctx context.Context, credentialsJSONPath string, tokens identitydomain.DeviceTokenRepository, drivers notifapp.DriverUserLookup) (*FCMPushDispatcher, error) {
	if credentialsJSONPath == "" {
		return nil, errors.New("empty firebase credentials path")
	}
	app, err := firebase.NewApp(ctx, nil, option.WithCredentialsFile(credentialsJSONPath))
	if err != nil {
		return nil, err
	}
	msgClient, err := app.Messaging(ctx)
	if err != nil {
		return nil, err
	}
	return NewFCMPushDispatcher(FCMPushDispatcherConfig{
		MessagingClient: &firebaseMessagingClient{client: msgClient},
		Tokens:          tokens,
		Drivers:         drivers,
	}), nil
}

// NewFCMPushDispatcher constructs a dispatcher with an injectable messaging client (tests).
func NewFCMPushDispatcher(cfg FCMPushDispatcherConfig) *FCMPushDispatcher {
	return &FCMPushDispatcher{
		msg:     cfg.MessagingClient,
		tokens:  cfg.Tokens,
		drivers: cfg.Drivers,
	}
}

func (d *FCMPushDispatcher) SendRouteChangeToDrivers(ctx context.Context, tenantID uuid.UUID, userIDs []uuid.UUID, p notifdomain.RouteChangeParams) error {
	message := notifapp.BuildRouteChangeDriverMessage(p)
	data := notifapp.RouteChangeDataPayload(message, p.RouteExecutionID)
	return d.sendToDriverUsers(ctx, tenantID, userIDs, data, "push_route_change_driver")
}

func (d *FCMPushDispatcher) SendRouteChangeToPassengers(ctx context.Context, tenantID uuid.UUID, userIDs []uuid.UUID, p notifdomain.RouteChangeParams) error {
	message := notifapp.BuildRouteChangePassengerMessage(p)
	data := notifapp.RouteChangeDataPayload(message, p.RouteExecutionID)
	return d.sendToPassengerUsers(ctx, tenantID, userIDs, data, "push_route_change_passenger")
}

func (d *FCMPushDispatcher) SendRouteAssignToDriver(ctx context.Context, tenantID, driverID, routeExecutionID uuid.UUID) error {
	if d == nil || d.msg == nil {
		return nil
	}
	if d.drivers == nil {
		slog.InfoContext(ctx, "push_route_assign_skip_no_driver_lookup", "tenant_id", tenantID, "driver_id", driverID)
		return nil
	}
	userID, err := d.drivers.DriverUserID(ctx, tenantID, driverID)
	if err != nil {
		return err
	}
	if userID == uuid.Nil {
		slog.InfoContext(ctx, "push_route_assign_skip_no_user", "tenant_id", tenantID, "driver_id", driverID)
		return nil
	}
	message := notifapp.BuildRouteAssignDriverMessage()
	data := notifapp.RouteChangeDataPayload(message, &routeExecutionID)
	return d.sendToDriverUsers(ctx, tenantID, []uuid.UUID{userID}, data, "push_route_assign")
}

func (d *FCMPushDispatcher) sendToDriverUsers(ctx context.Context, tenantID uuid.UUID, userIDs []uuid.UUID, data map[string]string, logEvent string) error {
	if d == nil || d.msg == nil || d.tokens == nil {
		return nil
	}
	tokens, err := d.collectDriverTokens(ctx, tenantID, userIDs)
	if err != nil {
		return err
	}
	return d.multicast(ctx, tenantID, tokens, data, logEvent)
}

func (d *FCMPushDispatcher) sendToPassengerUsers(ctx context.Context, tenantID uuid.UUID, userIDs []uuid.UUID, data map[string]string, logEvent string) error {
	if d == nil || d.msg == nil || d.tokens == nil {
		return nil
	}
	tokens, err := d.collectPassengerTokens(ctx, tenantID, userIDs)
	if err != nil {
		return err
	}
	return d.multicast(ctx, tenantID, tokens, data, logEvent)
}

func (d *FCMPushDispatcher) collectDriverTokens(ctx context.Context, tenantID uuid.UUID, userIDs []uuid.UUID) ([]string, error) {
	seen := make(map[string]struct{})
	var out []string
	for _, uid := range userIDs {
		if uid == uuid.Nil {
			continue
		}
		toks, err := d.tokens.ListDriverFCMTokensByUser(ctx, tenantID, uid)
		if err != nil {
			return nil, err
		}
		for _, t := range toks {
			if t == "" {
				continue
			}
			if _, ok := seen[t]; ok {
				continue
			}
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	return out, nil
}

func (d *FCMPushDispatcher) collectPassengerTokens(ctx context.Context, tenantID uuid.UUID, userIDs []uuid.UUID) ([]string, error) {
	seen := make(map[string]struct{})
	var out []string
	for _, uid := range userIDs {
		if uid == uuid.Nil {
			continue
		}
		toks, err := d.tokens.ListPassengerFCMTokensByUser(ctx, tenantID, uid)
		if err != nil {
			return nil, err
		}
		for _, t := range toks {
			if t == "" {
				continue
			}
			if _, ok := seen[t]; ok {
				continue
			}
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	return out, nil
}

func (d *FCMPushDispatcher) multicast(ctx context.Context, tenantID uuid.UUID, tokens []string, data map[string]string, logEvent string) error {
	if len(tokens) == 0 {
		slog.InfoContext(ctx, "push_skip_no_tokens", "tenant_id", tenantID, "event", logEvent)
		return nil
	}
	batchSize := notifdomain.MaxMulticastBatchSize
	var lastErr error
	for i := 0; i < len(tokens); i += batchSize {
		end := i + batchSize
		if end > len(tokens) {
			end = len(tokens)
		}
		chunk := tokens[i:end]
		_, err := d.msg.SendEachForMulticast(ctx, &messaging.MulticastMessage{
			Tokens: chunk,
			Data:   data,
		})
		if err != nil {
			lastErr = err
			slog.WarnContext(ctx, "push_send_failed", "tenant_id", tenantID, "event", logEvent, "token_count", len(chunk), "err", err)
			continue
		}
		slog.InfoContext(ctx, "push_sent", "tenant_id", tenantID, "event", logEvent, "token_count", len(chunk))
	}
	return lastErr
}
