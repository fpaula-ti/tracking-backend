package application

import "github.com/FlavioVilaca/tracking/internal/identity/domain"

// officeRolePrecedence assigns a lower number to a higher-privilege office role
// (JWT carries a single role; this picks deterministically when user_roles has many).
var officeRolePrecedence = map[string]int{
	"platform_admin":      0,
	"platform_operations": 1,
	"platform_finance":    2,
	"platform_analyst":    3,
	"tenant_admin":        10,
	"route_manager":       11,
	"finance":             12,
	"operations":          13,
	"viewer":              14,
}

func officeRoleRank(name string) int {
	if p, ok := officeRolePrecedence[name]; ok {
		return p
	}
	return 1000
}

// PickPrimaryOfficeRole chooses the role/scope embedded in backend-issued JWTs for
// office users with multiple assignments. Unknown role names sort after known ones.
func PickPrimaryOfficeRole(roles []domain.OfficeRoleRef) (name string, scope string, ok bool) {
	if len(roles) == 0 {
		return "", "", false
	}
	best := roles[0]
	bestRank := officeRoleRank(best.Name)
	for i := 1; i < len(roles); i++ {
		r := roles[i]
		rank := officeRoleRank(r.Name)
		if rank < bestRank || (rank == bestRank && r.Name < best.Name) {
			best = r
			bestRank = rank
		}
	}
	return best.Name, best.Scope, true
}
