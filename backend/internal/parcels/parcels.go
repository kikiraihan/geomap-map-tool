// Package parcels: proxy lapisan batas persil (vektor) untuk fitur "magnet" di peta.
//
// Sumber dikonfigurasi lewat PARCEL_SOURCE_URL — URL template yang mengembalikan GeoJSON
// FeatureCollection untuk satu bbox WGS 84, mis. OGC WFS (outputFormat=application/json) atau
// ArcGIS FeatureServer /query?f=geojson. Placeholder: {minx} {miny} {maxx} {maxy}.
//
// Proxy ini: membatasi ukuran bbox (hanya zoom dekat), menyaring geometri jadi Polygon /
// MultiPolygon tanpa atribut, dan menyimpan cache di memori. Pastikan Anda berhak memakai
// sumber data yang dikonfigurasi (lihat disclaimer di aplikasi).
package parcels

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MaxSpanDeg: bbox maksimal per permintaan (± 1,1 km). Frontend meminta per petak.
const MaxSpanDeg = 0.01

type Proxy struct {
	URL string
	// URLFunc (opsional) dipanggil tiap permintaan — dipakai agar URL sumber bisa diganti
	// dari dashboard admin tanpa restart. Bila nil, URL dipakai.
	URLFunc func() string

	HTTP *http.Client
	TTL  time.Duration

	mu    sync.Mutex
	cache map[string]entry
}

type entry struct {
	body []byte
	at   time.Time
}

func New(url string) *Proxy {
	return &Proxy{URL: url, HTTP: &http.Client{Timeout: 20 * time.Second}, TTL: 6 * time.Hour, cache: map[string]entry{}}
}

func (p *Proxy) source() string {
	if p == nil {
		return ""
	}
	if p.URLFunc != nil {
		return p.URLFunc()
	}
	return p.URL
}

func (p *Proxy) Enabled() bool { return p.source() != "" }

func (p *Proxy) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/parcels", p.handle)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (p *Proxy) handle(w http.ResponseWriter, r *http.Request) {
	if !p.Enabled() {
		writeErr(w, http.StatusNotFound, "lapisan persil belum dikonfigurasi")
		return
	}
	parts := strings.Split(r.URL.Query().Get("bbox"), ",")
	if len(parts) != 4 {
		writeErr(w, 400, "bbox=minx,miny,maxx,maxy wajib")
		return
	}
	var b [4]float64
	for i, s := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			writeErr(w, 400, "bbox tidak valid")
			return
		}
		b[i] = v
	}
	if b[0] >= b[2] || b[1] >= b[3] || b[2]-b[0] > MaxSpanDeg+1e-9 || b[3]-b[1] > MaxSpanDeg+1e-9 ||
		b[0] < -180 || b[2] > 180 || b[1] < -90 || b[3] > 90 {
		writeErr(w, 400, "bbox terlalu besar atau di luar jangkauan — perbesar peta (zoom in)")
		return
	}
	src := p.source()
	key := fmt.Sprintf("%.6f,%.6f,%.6f,%.6f|%s", b[0], b[1], b[2], b[3], src)
	body, err := p.fetch(r, key, src, b)
	if err != nil {
		slog.Warn("sumber persil", "err", err)
		writeErr(w, http.StatusBadGateway, "sumber data persil sedang tidak bisa dijangkau")
		return
	}
	w.Header().Set("Content-Type", "application/geo+json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(body)
}

func (p *Proxy) fetch(r *http.Request, key, src string, b [4]float64) ([]byte, error) {
	p.mu.Lock()
	if e, ok := p.cache[key]; ok && time.Since(e.at) < p.TTL {
		p.mu.Unlock()
		return e.body, nil
	}
	p.mu.Unlock()

	f := func(v float64) string { return strconv.FormatFloat(v, 'f', 7, 64) }
	url := strings.NewReplacer("{minx}", f(b[0]), "{miny}", f(b[1]), "{maxx}", f(b[2]), "{maxy}", f(b[3])).Replace(src)
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/geo+json, application/json")
	req.Header.Set("User-Agent", "GeoMap-Tools/1.0")
	resp, err := p.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	body, err := sanitize(raw)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	if len(p.cache) > 5000 {
		p.cache = map[string]entry{}
	}
	p.cache[key] = entry{body: body, at: time.Now()}
	p.mu.Unlock()
	return body, nil
}

// sanitize: hanya Polygon/MultiPolygon, atribut dibuang (data pribadi pemilik tidak diteruskan).
func sanitize(raw []byte) ([]byte, error) {
	var in struct {
		Features []struct {
			Geometry *struct {
				Type        string          `json:"type"`
				Coordinates json.RawMessage `json:"coordinates"`
			} `json:"geometry"`
		} `json:"features"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("jawaban sumber bukan GeoJSON: %w", err)
	}
	type geom struct {
		Type        string          `json:"type"`
		Coordinates json.RawMessage `json:"coordinates"`
	}
	type feat struct {
		Type       string         `json:"type"`
		Geometry   geom           `json:"geometry"`
		Properties map[string]any `json:"properties"`
	}
	out := struct {
		Type     string `json:"type"`
		Features []feat `json:"features"`
	}{Type: "FeatureCollection", Features: []feat{}}
	for _, f := range in.Features {
		if f.Geometry == nil || (f.Geometry.Type != "Polygon" && f.Geometry.Type != "MultiPolygon") {
			continue
		}
		out.Features = append(out.Features, feat{Type: "Feature", Geometry: geom{f.Geometry.Type, f.Geometry.Coordinates}, Properties: map[string]any{}})
		if len(out.Features) >= 5000 {
			break
		}
	}
	return json.Marshal(out)
}
