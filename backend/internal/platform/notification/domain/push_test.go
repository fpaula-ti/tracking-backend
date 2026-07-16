package domain

import "testing"

func TestMaxMulticastBatchSize(t *testing.T) {
	t.Parallel()
	if MaxMulticastBatchSize != 500 {
		t.Fatalf("expected 500, got %d", MaxMulticastBatchSize)
	}
}
