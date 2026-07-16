package application

import (
	"fmt"
	"strings"

	"github.com/google/uuid"

	notifdomain "github.com/FlavioVilaca/tracking/internal/platform/notification/domain"
)

const brazilianDateLayout = "02/01/2006"
const brazilianTimeLayout = "15:04"

// BuildRouteChangeDriverMessage formats the RN-14.12 driver push text.
func BuildRouteChangeDriverMessage(p notifdomain.RouteChangeParams) string {
	date := p.EffectiveDate.Format(brazilianDateLayout)
	name := strings.TrimSpace(p.RouteName)
	if name == "" {
		name = "atualizada"
	}
	return fmt.Sprintf(
		"A partir de %s, sua rota %s foi atualizada. Abra o app para ver o novo percurso.",
		date, name,
	)
}

// BuildRouteChangePassengerMessage formats the RN-21.13 passenger push text.
func BuildRouteChangePassengerMessage(p notifdomain.RouteChangeParams) string {
	date := p.EffectiveDate.Format(brazilianDateLayout)
	name := strings.TrimSpace(p.RouteName)
	if name == "" {
		name = "nova"
	}
	base := fmt.Sprintf(
		"A partir de %s, seu transporte será pela Rota %s.",
		date, name,
	)
	if p.ETATime == nil {
		return base
	}
	return base + fmt.Sprintf(" Horário previsto de chegada no seu ponto: ~%s.", p.ETATime.Format(brazilianTimeLayout))
}

// BuildRouteAssignDriverMessage is the operational assign push (M09 PATCH awaiting_driver).
func BuildRouteAssignDriverMessage() string {
	return "Nova atribuição de rota. Abra o app motorista para sincronizar."
}

// RouteChangeDataPayload builds FCM data keys consumed by mobile apps.
func RouteChangeDataPayload(message string, routeExecutionID *uuid.UUID) map[string]string {
	data := map[string]string{
		"route_update_message": message,
	}
	if routeExecutionID != nil && *routeExecutionID != uuid.Nil {
		data["route_execution_id"] = routeExecutionID.String()
	}
	return data
}
