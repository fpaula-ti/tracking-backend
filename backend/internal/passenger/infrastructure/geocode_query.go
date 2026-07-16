package infrastructure

import (
	"fmt"
	"strings"

	"github.com/FlavioVilaca/tracking/internal/passenger/domain"
)

func buildGeocodeQuery(q domain.AddressQuery) string {
	addr := strings.TrimSpace(q.Address)
	city := strings.TrimSpace(q.City)
	state := strings.TrimSpace(q.State)
	var parts []string
	if addr != "" {
		parts = append(parts, addr)
	}
	if city != "" && state != "" {
		parts = append(parts, fmt.Sprintf("%s - %s", city, state))
	} else if city != "" {
		parts = append(parts, city)
	} else if state != "" {
		parts = append(parts, state)
	}
	parts = append(parts, "Brasil")
	return strings.Join(parts, ", ")
}
