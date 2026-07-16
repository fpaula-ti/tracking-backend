package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

func TestConflictUserError_ErrorMessage(t *testing.T) {
	err := &domain.ConflictUserError{Field: "email"}
	assert.Contains(t, err.Error(), "email")
}
