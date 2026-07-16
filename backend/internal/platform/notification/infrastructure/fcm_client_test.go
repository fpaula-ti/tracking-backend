package infrastructure

import (
	"context"
	"testing"

	"firebase.google.com/go/v4/messaging"
)

func TestFirebaseMessagingClient_nilClient(t *testing.T) {
	t.Parallel()
	var c firebaseMessagingClient
	resp, err := c.SendEachForMulticast(context.Background(), &messaging.MulticastMessage{Tokens: []string{"x"}})
	if err != nil {
		t.Fatal(err)
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}
}
