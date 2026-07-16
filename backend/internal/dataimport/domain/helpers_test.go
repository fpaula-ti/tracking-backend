package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/FlavioVilaca/tracking/internal/dataimport/domain"
)

func TestDigitsOnly(t *testing.T) {
	assert.Equal(t, "12345678909", domain.DigitsOnly("123.456.789-09"))
	assert.Equal(t, "", domain.DigitsOnly(""))
}
