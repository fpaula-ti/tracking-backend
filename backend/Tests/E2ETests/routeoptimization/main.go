// Manual local E2E runner. It is intentionally outside CI and calls real PostGIS, VROOM and OSRM.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	optimization "github.com/FlavioVilaca/tracking/internal/routeoptimization"
)

type reportRow struct {
	Tenant    string              `json:"tenant"`
	StudyID   uuid.UUID           `json:"study_id"`
	Status    optimization.Status `json:"status"`
	Baseline  routeSet            `json:"baseline"`
	Optimized routeSet            `json:"optimized"`
}

type routeSet struct {
	Vehicles    int                                 `json:"vehicles"`
	DistanceKM  float64                             `json:"distance_km"`
	DurationMin int64                               `json:"duration_min"`
	Unassigned  int                                 `json:"unassigned"`
	Routes      []optimization.ProposedRouteSummary `json:"routes"`
}

func main() {
	ctx := context.Background()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		panic("DATABASE_URL is required")
	}
	vroomURL := os.Getenv("VROOM_BASE_URL")
	if vroomURL == "" {
		vroomURL = "http://localhost:3001"
	}
	osrmURL := strings.TrimRight(os.Getenv("OSRM_BASE_URL"), "/")
	if osrmURL == "" {
		osrmURL = "http://localhost:5000"
	}
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		panic(err)
	}
	defer pool.Close()
	repo := optimization.NewRepository(pool)
	rows, err := pool.Query(ctx, `SELECT t.id,t.name,u.id FROM tenants t JOIN users u ON u.tenant_id=t.id WHERE t.slug LIKE 'e2e-factory-%' AND u.email LIKE 'manager-%@e2e.local' ORDER BY t.slug`)
	if err != nil {
		panic(err)
	}
	defer rows.Close()
	worker := optimization.NewWorker(repo, optimization.NewVROOMClient(vroomURL), "manual-e2e")
	var report []reportRow
	for rows.Next() {
		var tenantID, userID uuid.UUID
		var tenant string
		if err := rows.Scan(&tenantID, &tenant, &userID); err != nil {
			panic(err)
		}
		baseline, err := loadBaseline(ctx, pool, tenantID, osrmURL)
		if err != nil {
			panic(err)
		}
		study, err := repo.CreateStudy(ctx, tenantID, userID, "E2E otimização "+tenant, "08:00")
		if err != nil {
			panic(err)
		}
		if err = worker.RunOnce(ctx); err != nil {
			panic(err)
		}
		detail, err := repo.GetStudyDetail(ctx, tenantID, study.ID)
		if err != nil {
			panic(err)
		}
		row := reportRow{Tenant: tenant, StudyID: study.ID, Status: detail.Status, Baseline: baseline, Optimized: routeSet{Unassigned: len(detail.Unassigned), Routes: detail.Routes}}
		if detail.Result != nil {
			row.Optimized.Vehicles = detail.Result.VehicleCount
			row.Optimized.DistanceKM = float64(detail.Result.DistanceMeters) / 1000
			row.Optimized.DurationMin = detail.Result.DurationSeconds / 60
		}
		if row.Status != optimization.StatusCompleted || row.Optimized.Unassigned != 0 {
			panic("E2E must produce a complete, approvable study; got " + string(row.Status))
		}
		created, err := repo.Approve(ctx, tenantID, study.ID, userID)
		if err != nil {
			panic("E2E approval must materialize route drafts: " + err.Error())
		}
		if len(created) != len(detail.Routes) {
			panic("E2E approval created an unexpected number of route drafts")
		}
		report = append(report, row)
	}
	if err = rows.Err(); err != nil {
		panic(err)
	}
	_, sourceFile, _, ok := runtime.Caller(0)
	if !ok {
		panic("cannot determine E2E source path")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(sourceFile), "..", "..", "..", ".."))
	dir := filepath.Join(repoRoot, "artifacts", "route-optimization", time.Now().Format("20060102-150405"))
	if err = os.MkdirAll(dir, 0755); err != nil {
		panic(err)
	}
	payload, _ := json.MarshalIndent(report, "", "  ")
	if err = os.WriteFile(filepath.Join(dir, "summary.json"), payload, 0644); err != nil {
		panic(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "metrics.json"), payload, 0644); err != nil {
		panic(err)
	}
	html := `<!doctype html><meta charset="utf-8"><title>Route optimization E2E</title><style>body{font:16px system-ui;margin:2rem}.bar{height:22px;background:#176b87;margin:4px;color:white;padding-left:6px}</style><h1>Comparação: baseline aleatório × otimização</h1><p><a href="before-map.html">Mapa do baseline</a> · <a href="after-map.html">Mapa otimizado</a> · <a href="comparison-map.html">Comparar camadas</a></p><table border="1" cellpadding="6"><tr><th>Fábrica</th><th>Status</th><th>Veículos antes/depois</th><th>Km antes/depois</th><th>Min antes/depois</th><th>Não atendidos</th></tr>`
	for _, row := range report {
		html += fmt.Sprintf("<tr><td>%s</td><td>%s</td><td>%d / %d</td><td>%.1f / %.1f</td><td>%d / %d</td><td>%d</td></tr>", row.Tenant, row.Status, row.Baseline.Vehicles, row.Optimized.Vehicles, row.Baseline.DistanceKM, row.Optimized.DistanceKM, row.Baseline.DurationMin, row.Optimized.DurationMin, row.Optimized.Unassigned)
	}
	html += "</table><h2>Gráficos</h2><p>As barras representam veículos, distância (km), duração (minutos) e não atendidos.</p>"
	for _, row := range report {
		html += fmt.Sprintf("<h3>%s</h3><div class=bar style='width:%dpx'>km baseline: %.1f</div><div class=bar style='width:%dpx'>km otimizado: %.1f</div><div class=bar style='width:%dpx'>veículos baseline/otimizado: %d / %d</div>", row.Tenant, int(row.Baseline.DistanceKM/3), row.Baseline.DistanceKM, int(row.Optimized.DistanceKM/3), row.Optimized.DistanceKM, max(40, row.Baseline.Vehicles*12), row.Baseline.Vehicles, row.Optimized.Vehicles)
	}
	html += "</table>"
	if err = os.WriteFile(filepath.Join(dir, "report.html"), []byte(html), 0644); err != nil {
		panic(err)
	}
	if err = writeMap(filepath.Join(dir, "before-map.html"), payload, "baseline", "#cc4b37"); err != nil {
		panic(err)
	}
	if err = writeMap(filepath.Join(dir, "after-map.html"), payload, "optimized", "#176b87"); err != nil {
		panic(err)
	}
	if err = writeComparisonMap(filepath.Join(dir, "comparison-map.html"), payload); err != nil {
		panic(err)
	}
	if err = writeComparisonMap(filepath.Join(dir, "map.html"), payload); err != nil {
		panic(err)
	}
	fmt.Println("Artifacts:", dir)
}

func loadBaseline(ctx context.Context, pool *pgxpool.Pool, tenantID uuid.UUID, osrmURL string) (routeSet, error) {
	var destination optimization.Point
	if err := pool.QueryRow(ctx, `SELECT destination_lat::float8,destination_lng::float8 FROM tenants WHERE id=$1`, tenantID).Scan(&destination.Lat, &destination.Lng); err != nil {
		return routeSet{}, err
	}
	rows, err := pool.Query(ctx, `SELECT r.id,r.vehicle_id,r.carrier_id,c.base_lat::float8,c.base_lng::float8 FROM routes r JOIN carriers c ON c.id=r.carrier_id WHERE r.tenant_id=$1 AND r.internal_code LIKE 'BASE-%' ORDER BY r.internal_code`, tenantID)
	if err != nil {
		return routeSet{}, err
	}
	defer rows.Close()
	set := routeSet{Routes: []optimization.ProposedRouteSummary{}}
	for rows.Next() {
		var routeID, vehicleID, carrierID uuid.UUID
		var start optimization.Point
		if err := rows.Scan(&routeID, &vehicleID, &carrierID, &start.Lat, &start.Lng); err != nil {
			return routeSet{}, err
		}
		points := []optimization.Point{start}
		var passengers int
		stops, err := pool.Query(ctx, `SELECT residential_lat::float8,residential_lng::float8 FROM passengers WHERE route_id=$1 ORDER BY id`, routeID)
		if err != nil {
			return routeSet{}, err
		}
		for stops.Next() {
			var p optimization.Point
			if err := stops.Scan(&p.Lat, &p.Lng); err != nil {
				stops.Close()
				return routeSet{}, err
			}
			points = append(points, p)
			passengers++
		}
		if err := stops.Err(); err != nil {
			stops.Close()
			return routeSet{}, err
		}
		stops.Close()
		points = append(points, destination)
		distance, duration, polyline, err := osrmRoute(ctx, osrmURL, points)
		if err != nil {
			return routeSet{}, fmt.Errorf("baseline route %s: %w", routeID, err)
		}
		set.Routes = append(set.Routes, optimization.ProposedRouteSummary{ID: routeID, VehicleID: vehicleID, CarrierID: carrierID, RouteOrder: len(set.Routes) + 1, PassengerCount: passengers, DistanceMeters: distance, DurationSeconds: duration, EncodedPolyline: &polyline})
		set.DistanceKM += float64(distance) / 1000
		set.DurationMin += duration / 60
	}
	if err := rows.Err(); err != nil {
		return routeSet{}, err
	}
	set.Vehicles = len(set.Routes)
	return set, nil
}

func osrmRoute(ctx context.Context, baseURL string, points []optimization.Point) (int64, int64, string, error) {
	coords := make([]string, 0, len(points))
	for _, p := range points {
		coords = append(coords, fmt.Sprintf("%.6f,%.6f", p.Lng, p.Lat))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/route/v1/driving/"+strings.Join(coords, ";")+"?overview=full&geometries=polyline", nil)
	if err != nil {
		return 0, 0, "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, 0, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return 0, 0, "", fmt.Errorf("OSRM %s: %s", resp.Status, body)
	}
	var body struct {
		Code   string `json:"code"`
		Routes []struct {
			Distance float64 `json:"distance"`
			Duration float64 `json:"duration"`
			Geometry string  `json:"geometry"`
		} `json:"routes"`
	}
	if err = json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0, 0, "", err
	}
	if body.Code != "Ok" || len(body.Routes) == 0 {
		return 0, 0, "", fmt.Errorf("OSRM returned %s", body.Code)
	}
	r := body.Routes[0]
	return int64(r.Distance), int64(r.Duration), r.Geometry, nil
}

func writeMap(path string, payload []byte, key, color string) error {
	html := `<!doctype html><meta charset="utf-8"><title>Mapa de rotas</title><link rel="stylesheet" href="https://unpkg.com/leaflet@1.9.4/dist/leaflet.css"><style>#map{height:95vh}body{margin:0}</style><div id="map"></div><script src="https://unpkg.com/leaflet@1.9.4/dist/leaflet.js"></script><script>const studies=` + string(payload) + `;const map=L.map('map').setView([-3.119,-60.021],11);L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png',{attribution:'© OpenStreetMap'}).addTo(map);function d(s){let i=0,a=0,o=0,x=[];while(i<s.length){let b,q=0,r=0;do{b=s.charCodeAt(i++)-63;r|=(b&31)<<q;q+=5}while(b>=32);a+=r&1?~(r>>1):r>>1;q=0;r=0;do{b=s.charCodeAt(i++)-63;r|=(b&31)<<q;q+=5}while(b>=32);o+=r&1?~(r>>1):r>>1;x.push([a/1e5,o/1e5])}return x}let b=[];studies.forEach(s=>s['` + key + `'].routes.forEach(r=>{if(r.encoded_polyline){let p=d(r.encoded_polyline);b.push(...p);L.polyline(p,{color:'` + color + `'}).addTo(map).bindPopup(s.tenant+' · '+r.passenger_count+' colaboradores')} }));if(b.length)map.fitBounds(b,{padding:[20,20]});</script>`
	return os.WriteFile(path, []byte(html), 0644)
}

func writeComparisonMap(path string, payload []byte) error {
	html := `<!doctype html><meta charset="utf-8"><title>Comparação de rotas</title><link rel="stylesheet" href="https://unpkg.com/leaflet@1.9.4/dist/leaflet.css"><style>#map{height:95vh}body{margin:0}</style><div id="map"></div><script src="https://unpkg.com/leaflet@1.9.4/dist/leaflet.js"></script><script>const studies=` + string(payload) + `;const map=L.map('map').setView([-3.119,-60.021],11);L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png',{attribution:'© OpenStreetMap'}).addTo(map);function d(s){let i=0,a=0,o=0,x=[];while(i<s.length){let b,q=0,r=0;do{b=s.charCodeAt(i++)-63;r|=(b&31)<<q;q+=5}while(b>=32);a+=r&1?~(r>>1):r>>1;q=0;r=0;do{b=s.charCodeAt(i++)-63;r|=(b&31)<<q;q+=5}while(b>=32);o+=r&1?~(r>>1):r>>1;x.push([a/1e5,o/1e5])}return x}let before=L.layerGroup(),after=L.layerGroup(),b=[];studies.forEach(s=>['baseline','optimized'].forEach(k=>s[k].routes.forEach(r=>{if(r.encoded_polyline){let p=d(r.encoded_polyline);b.push(...p);L.polyline(p,{color:k==='baseline'?'#cc4b37':'#176b87'}).addTo(k==='baseline'?before:after)})));before.addTo(map);after.addTo(map);L.control.layers({'Baseline aleatório':before},{'Otimizado':after}).addTo(map);if(b.length)map.fitBounds(b,{padding:[20,20]});</script>`
	return os.WriteFile(path, []byte(html), 0644)
}
