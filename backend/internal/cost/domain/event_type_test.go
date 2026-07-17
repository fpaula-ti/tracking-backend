package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEventType_Valid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		et   EventType
		want bool
	}{
		{EventFuelSupply, true},
		{EventType("maintenance"), false},
		{EventType("fixed_charge"), false},
		{EventType("reversal"), false},
		{EventType("adjustment"), false},
		{EventType("unknown"), false},
		{EventType(""), false},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(string(tc.et), func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, tc.et.Valid())
			require.Equal(t, string(tc.et), tc.et.String())
		})
	}
}
