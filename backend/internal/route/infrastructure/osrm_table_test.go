package infrastructure

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOSRMTableClient_DurationMatrix_OK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/table/v1/driving/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"Ok","durations":[[0,120],[130,0]]}`))
	}))
	defer srv.Close()

	c := NewOSRMTableClient(srv.URL, srv.Client())
	m, err := c.DurationMatrix(context.Background(), []struct{ Lat, Lng float64 }{
		{-23, -46}, {-24, -47},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 2 || m[0][1] != 120 {
		t.Fatalf("matrix: %+v", m)
	}
}

func TestOSRMTableClient_EmptyBaseURL(t *testing.T) {
	c := NewOSRMTableClient("", nil)
	_, err := c.DurationMatrix(context.Background(), []struct{ Lat, Lng float64 }{{1, 2}})
	if err == nil {
		t.Fatal("expected error")
	}
}
