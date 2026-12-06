package parcels

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProxy(t *testing.T) {
	hits := 0
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Query().Get("bbox") != "106.8200000,-6.1800000,106.8250000,-6.1750000" {
			t.Errorf("bbox ke sumber: %s", r.URL.RawQuery)
		}
		w.Write([]byte(`{"type":"FeatureCollection","features":[
			{"type":"Feature","properties":{"pemilik":"rahasia"},"geometry":{"type":"Polygon","coordinates":[[[106.821,-6.176],[106.822,-6.176],[106.822,-6.177],[106.821,-6.176]]]}},
			{"type":"Feature","properties":{},"geometry":{"type":"Point","coordinates":[106.821,-6.176]}}]}`))
	}))
	defer src.Close()
	p := New(src.URL + "/wfs?bbox={minx},{miny},{maxx},{maxy}")
	mux := http.NewServeMux()
	p.Routes(mux)
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/parcels?bbox=106.82,-6.18,106.825,-6.175", nil))
		if w.Code != 200 || strings.Contains(w.Body.String(), "rahasia") || strings.Contains(w.Body.String(), "Point") ||
			!strings.Contains(w.Body.String(), `"Polygon"`) {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	if hits != 1 {
		t.Fatalf("cache tidak dipakai: %d hit", hits)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/parcels?bbox=106,-7,107,-6", nil))
	if w.Code != 400 {
		t.Fatalf("bbox besar harus 400, dapat %d", w.Code)
	}
}
