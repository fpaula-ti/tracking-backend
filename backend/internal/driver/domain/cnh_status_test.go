package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/FlavioVilaca/tracking/internal/driver/domain"
)

func TestResolveCNHStatus(t *testing.T) {
	today := time.Date(2026, 7, 3, 15, 0, 0, 0, time.UTC)

	expired := today.AddDate(0, 0, -1)
	assert.Equal(t, domain.CNHStatusExpired, domain.ResolveCNHStatus(&expired, today))

	expiring := today.AddDate(0, 0, 15)
	assert.Equal(t, domain.CNHStatusExpiring, domain.ResolveCNHStatus(&expiring, today))

	valid := today.AddDate(0, 0, 31)
	assert.Equal(t, domain.CNHStatusValid, domain.ResolveCNHStatus(&valid, today))

	assert.Equal(t, domain.CNHStatusValid, domain.ResolveCNHStatus(nil, today))
}

func TestDaysUntilCNHExpiry(t *testing.T) {
	today := time.Date(2026, 7, 3, 0, 0, 0, 0, time.UTC)
	exp := today.AddDate(0, 0, 10)
	days := domain.DaysUntilCNHExpiry(&exp, today)
	assert.NotNil(t, days)
	assert.Equal(t, 10, *days)

	assert.Nil(t, domain.DaysUntilCNHExpiry(nil, today))
}
