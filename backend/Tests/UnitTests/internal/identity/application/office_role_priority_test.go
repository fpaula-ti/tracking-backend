package application_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/identity/application"
	"github.com/FlavioVilaca/tracking/internal/identity/domain"
)

func TestPickPrimaryOfficeRole_Empty(t *testing.T) {
	_, _, ok := application.PickPrimaryOfficeRole(nil)
	assert.False(t, ok)
	_, _, ok = application.PickPrimaryOfficeRole([]domain.OfficeRoleRef{})
	assert.False(t, ok)
}

func TestPickPrimaryOfficeRole_Single(t *testing.T) {
	name, scope, ok := application.PickPrimaryOfficeRole([]domain.OfficeRoleRef{
		{Name: "operations", Scope: "tenant"},
	})
	require.True(t, ok)
	assert.Equal(t, "operations", name)
	assert.Equal(t, "tenant", scope)
}

func TestPickPrimaryOfficeRole_TenantAdminWins(t *testing.T) {
	name, scope, ok := application.PickPrimaryOfficeRole([]domain.OfficeRoleRef{
		{Name: "operations", Scope: "tenant"},
		{Name: "tenant_admin", Scope: "tenant"},
	})
	require.True(t, ok)
	assert.Equal(t, "tenant_admin", name)
	assert.Equal(t, "tenant", scope)
}

func TestPickPrimaryOfficeRole_TieBreakLexicographic(t *testing.T) {
	// Same unknown rank → stable by name
	name, _, ok := application.PickPrimaryOfficeRole([]domain.OfficeRoleRef{
		{Name: "custom_z", Scope: "tenant"},
		{Name: "custom_a", Scope: "tenant"},
	})
	require.True(t, ok)
	assert.Equal(t, "custom_a", name)
}
