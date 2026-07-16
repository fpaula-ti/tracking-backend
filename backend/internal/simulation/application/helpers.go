package application

import (
	"encoding/json"
)

type simulationParameters struct {
	MaxRoutes int `json:"max_routes"`
}

func parseMaxRoutes(raw json.RawMessage, fallback int) int {
	if fallback <= 0 {
		fallback = 1
	}
	var p simulationParameters
	if err := json.Unmarshal(raw, &p); err != nil || p.MaxRoutes <= 0 {
		return fallback
	}
	return p.MaxRoutes
}

func floatPtr(v float64) *float64 { return &v }
