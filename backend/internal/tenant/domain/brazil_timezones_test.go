package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/FlavioVilaca/tracking/internal/tenant/domain"
)

func TestIsAllowedBrazilTimezone(t *testing.T) {
	assert.True(t, domain.IsAllowedBrazilTimezone("America/Sao_Paulo"))
	assert.True(t, domain.IsAllowedBrazilTimezone("America/Manaus"))
	assert.False(t, domain.IsAllowedBrazilTimezone("Europe/Lisbon"))
	assert.False(t, domain.IsAllowedBrazilTimezone(""))
	assert.False(t, domain.IsAllowedBrazilTimezone("America/New_York"))
}

func TestBrazilTimezonesForAPI_EveryEntryAllowed(t *testing.T) {
	for _, z := range domain.BrazilTimezonesForAPI() {
		assert.True(t, domain.IsAllowedBrazilTimezone(z.ID), z.ID)
		assert.NotEmpty(t, z.LabelPT)
	}
}
