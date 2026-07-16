package infrastructure

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"strings"

	"github.com/FlavioVilaca/tracking/internal/route/domain"
)

// FallbackRoutingEngine tries OSRM first; on timeout/5xx uses Haversine (gate D2).
type FallbackRoutingEngine struct {
	Primary  domain.RoutingEngine
	Fallback HaversineRoutingEngine
	Logger   *slog.Logger
}

// Route implements domain.RoutingEngine.
func (f FallbackRoutingEngine) Route(ctx context.Context, points []domain.LatLng) (domain.RouteGeometryResult, error) {
	res, err := f.Primary.Route(ctx, points)
	if err == nil {
		return res, nil
	}
	if !shouldRoutingFallback(err) {
		return domain.RouteGeometryResult{}, err
	}
	hav, err2 := f.Fallback.Route(ctx, points)
	if err2 != nil {
		return domain.RouteGeometryResult{}, err2
	}
	hav.Engine = domain.RoutingEngineHaversineFallback
	if f.Logger != nil {
		f.Logger.Warn("routing engine fallback to haversine",
			"routing_engine", domain.RoutingEngineHaversineFallback,
			"cause", err.Error(),
		)
	}
	return hav, nil
}

func shouldRoutingFallback(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	msg := err.Error()
	if strings.Contains(msg, "OSRM status 5") {
		return true
	}
	var statusErr *osrmHTTPStatusError
	if errors.As(err, &statusErr) && statusErr.code >= 500 {
		return true
	}
	// Connection refused, reset, etc.
	var opErr *net.OpError
	return errors.As(err, &opErr)
}

var _ domain.RoutingEngine = FallbackRoutingEngine{}
