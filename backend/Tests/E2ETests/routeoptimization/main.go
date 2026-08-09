// Manual local E2E runner. It is intentionally outside CI and calls real PostGIS, VROOM and OSRM.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	optimization "github.com/FlavioVilaca/tracking/internal/routeoptimization"
)

type reportRow struct {
	Tenant      string                              `json:"tenant"`
	StudyID     uuid.UUID                           `json:"study_id"`
	Status      optimization.Status                 `json:"status"`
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
		row := reportRow{Tenant: tenant, StudyID: study.ID, Status: detail.Status, Unassigned: len(detail.Unassigned), Routes: detail.Routes}
		if detail.Result != nil {
			row.Vehicles = detail.Result.VehicleCount
			row.DistanceKM = float64(detail.Result.DistanceMeters) / 1000
			row.DurationMin = detail.Result.DurationSeconds / 60
		}
		if row.Status != optimization.StatusCompleted && row.Status != optimization.StatusPartial {
			panic("unexpected study status: " + string(row.Status))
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
	html := `<!doctype html><meta charset="utf-8"><title>Route optimization E2E</title><style>body{font:16px system-ui;margin:2rem}.bar{height:22px;background:#176b87;margin:4px;color:white;padding-left:6px}</style><h1>Route optimization E2E</h1><table border="1" cellpadding="6"><tr><th>Factory</th><th>Status</th><th>Vehicles</th><th>Distance km</th><th>Duration min</th><th>Unassigned</th></tr>`
	for _, row := range report {
		html += fmt.Sprintf("<tr><td>%s</td><td>%s</td><td>%d</td><td>%.1f</td><td>%d</td><td>%d</td></tr><tr><td colspan=6><div class=bar style='width:%dpx'>%d vehicles</div></td></tr>", row.Tenant, row.Status, row.Vehicles, row.DistanceKM, row.DurationMin, row.Unassigned, row.Vehicles*18, row.Vehicles)
	}
	html += "</table><h2>Gráficos</h2><p>As barras representam veículos, distância (km), duração (minutos) e não atendidos.</p>"
	for _, row := range report {
		html += fmt.Sprintf("<h3>%s</h3><div class=bar style='width:%dpx'>veículos: %d</div><div class=bar style='width:%dpx'>distância: %.1f km</div><div class=bar style='width:%dpx'>duração: %d min</div><div class=bar style='width:%dpx'>não atendidos: %d</div>", row.Tenant, row.Vehicles*18, row.Vehicles, int(row.DistanceKM/3), row.DistanceKM, int(row.DurationMin/3), row.DurationMin, row.Unassigned*18, row.Unassigned)
	}
	html += "</table>"
	if err = os.WriteFile(filepath.Join(dir, "report.html"), []byte(html), 0644); err != nil {
		panic(err)
	}
	mapHTML := `<!doctype html><meta charset="utf-8"><title>Mapa — otimização de rotas</title><link rel="stylesheet" href="https://unpkg.com/leaflet@1.9.4/dist/leaflet.css"><style>#map{height:95vh}body{margin:0;font:14px system-ui}</style><div id="map"></div><script src="https://unpkg.com/leaflet@1.9.4/dist/leaflet.js"></script><script>const studies=` + string(payload) + `;const map=L.map('map').setView([-3.119,-60.021],11);L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png',{attribution:'© OpenStreetMap'}).addTo(map);function decode(s){let i=0,lat=0,lng=0,a=[];while(i<s.length){let b,sh=0,r=0;do{b=s.charCodeAt(i++)-63;r|=(b&31)<<sh;sh+=5}while(b>=32);lat+=r&1?~(r>>1):r>>1;sh=0;r=0;do{b=s.charCodeAt(i++)-63;r|=(b&31)<<sh;sh+=5}while(b>=32);lng+=r&1?~(r>>1):r>>1;a.push([lat/1e5,lng/1e5])}return a}let bounds=[];studies.forEach((s,n)=>s.routes.forEach(r=>{if(!r.encoded_polyline)return;const p=decode(r.encoded_polyline);bounds.push(...p);L.polyline(p,{color:['#176b87','#cc4b37','#5b8c5a'][n%3]}).addTo(map).bindPopup(s.tenant+' — '+r.passenger_count+' colaboradores')}));if(bounds.length)map.fitBounds(bounds,{padding:[20,20]});</script>`
	if err = os.WriteFile(filepath.Join(dir, "map.html"), []byte(mapHTML), 0644); err != nil {
		panic(err)
	}
	fmt.Println("Artifacts:", dir)
}
