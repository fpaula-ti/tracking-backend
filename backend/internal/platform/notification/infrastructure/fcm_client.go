package infrastructure

import (
	"context"

	"firebase.google.com/go/v4/messaging"
)

// MessagingClient abstracts Firebase multicast send for tests.
type MessagingClient interface {
	SendEachForMulticast(ctx context.Context, message *messaging.MulticastMessage) (*messaging.BatchResponse, error)
}

type firebaseMessagingClient struct {
	client *messaging.Client
}

func (c *firebaseMessagingClient) SendEachForMulticast(ctx context.Context, message *messaging.MulticastMessage) (*messaging.BatchResponse, error) {
	if c == nil || c.client == nil {
		return &messaging.BatchResponse{}, nil
	}
	return c.client.SendEachForMulticast(ctx, message)
}
