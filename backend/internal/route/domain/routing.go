package domain

// Route geometry engine identifiers (gate D2 — telemetry / API).
const (
	RoutingEngineOSRM              = "osrm"
	RoutingEngineHaversine         = "haversine"
	RoutingEngineHaversineFallback = "haversine_fallback"
)

// RouteGeometryResult is the output of RoutingEngine.Route (polyline + estimates + engine used).
type RouteGeometryResult struct {
	EncodedPolyline string
	DistanceKm      float64
	DurationMin     int
	Engine          string
}
