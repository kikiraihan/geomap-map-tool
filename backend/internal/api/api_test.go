package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/shapefile"
)

const fc = `{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"name":"Toko Maju Jaya"},
"geometry":{"type":"Polygon","coordinates":[[[106.8270,-6.1750],[106.8279,-6.1750],[106.8279,-6.1759],[106.8270,-6.1759],[106.8270,-6.1750]]]}}]}`

const bowtie = `{"type":"Polygon","coordinates":[[[106.0,-6.0],[106.01,-6.01],[106.01,-6.0],[106.0,-6.01],[106.0,-6.0]]]}`

func srv() http.Handler { return (&Server{}).Handler() }

func TestValidate(t *testing.T) {
	w := httptest.NewRecorder()
	srv().ServeHTTP(w, httptest.NewRequest("POST", "/api/validate", strings.NewReader(fc)))
	if w.Code != 200 {
		t.Fatalf("code %d: %s", w.Code, w.Body)
	}
	var rep struct {
		Valid       bool
		TotalAreaM2 float64 `json:"total_area_m2"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &rep)
	if !rep.Valid || rep.TotalAreaM2 < 9000 {
		t.Fatalf("laporan salah: %s", w.Body)
	}
}

func TestExport(t *testing.T) {
	w := httptest.NewRecorder()
	srv().ServeHTTP(w, httptest.NewRequest("POST", "/api/export/shp?crs=3857", strings.NewReader(fc)))
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("code %d: %s", w.Code, w.Body)
	}
	if !strings.Contains(w.Header().Get("Content-Disposition"), "toko_maju_jaya.zip") {
		t.Fatalf("nama file: %s", w.Header().Get("Content-Disposition"))
	}
	feats, err := shapefile.ReadZip(w.Body.Bytes())
	if err != nil || len(feats) != 1 {
		t.Fatalf("zip tidak terbaca: %v", err)
	}

	w = httptest.NewRecorder()
	srv().ServeHTTP(w, httptest.NewRequest("POST", "/api/export/shp", strings.NewReader(bowtie)))
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bowtie harus 422, dapat %d", w.Code)
	}
}

func upload(t *testing.T, url, name, content string) *httptest.ResponseRecorder {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write([]byte(content))
	_ = mw.Close()
	req := httptest.NewRequest("POST", url, &b)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	srv().ServeHTTP(w, req)
	return w
}

const kmlDoc = `<kml><Document><Placemark><name>Lahan</name><Polygon><outerBoundaryIs><LinearRing><coordinates>
106.8270,-6.1750 106.8279,-6.1750 106.8279,-6.1759 106.8270,-6.1759 106.8270,-6.1750</coordinates></LinearRing></outerBoundaryIs></Polygon></Placemark></Document></kml>`

func TestImportAndConvert(t *testing.T) {
	w := upload(t, "/api/import", "lahan.kml", kmlDoc)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"Lahan"`) {
		t.Fatalf("import gagal %d: %s", w.Code, w.Body)
	}
	w = upload(t, "/api/convert", "Lahan Saya.kml", kmlDoc)
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), "lahan_saya.zip") {
		t.Fatalf("convert gagal %d: %s", w.Code, w.Body)
	}
	// re-import zip hasil konversi
	w2 := upload(t, "/api/import", "lahan_saya.zip", w.Body.String())
	if w2.Code != 200 || !strings.Contains(w2.Body.String(), "106.827") {
		t.Fatalf("import zip gagal %d: %s", w2.Code, w2.Body)
	}
	w = upload(t, "/api/import", "x.txt", "abc")
	if w.Code != 400 {
		t.Fatalf("format tak didukung harus 400: %d", w.Code)
	}
}

func TestSafeName(t *testing.T) {
	cases := map[string]string{"": "polygon_kkpr", "Toko Ñ / Jaya!!": "toko_jaya", "../../etc": "etc"}
	for in, want := range cases {
		if got := SafeName(in); got != want {
			t.Errorf("SafeName(%q)=%q want %q", in, got, want)
		}
	}
}

func TestExportFormats(t *testing.T) {
	for _, c := range []struct{ format, ctype, ext, want string }{
		{"kml", "application/vnd.google-earth.kml+xml", ".kml", "<Placemark><name>Toko Maju Jaya</name>"},
		{"geojson", "application/geo+json", ".geojson", `"FeatureCollection"`},
		{"csv", "text/csv; charset=utf-8", "_koordinat.csv", "Toko Maju Jaya;1;-6.17500000;106.82700000"},
	} {
		w := httptest.NewRecorder()
		srv().ServeHTTP(w, httptest.NewRequest("POST", "/api/export?format="+c.format, strings.NewReader(fc)))
		if w.Code != 200 || w.Header().Get("Content-Type") != c.ctype {
			t.Fatalf("%s: code %d ctype %s", c.format, w.Code, w.Header().Get("Content-Type"))
		}
		if !strings.Contains(w.Header().Get("Content-Disposition"), "toko_maju_jaya"+c.ext) || !strings.Contains(w.Body.String(), c.want) {
			t.Fatalf("%s: %s\n%s", c.format, w.Header().Get("Content-Disposition"), w.Body)
		}
	}
	w := httptest.NewRecorder()
	srv().ServeHTTP(w, httptest.NewRequest("POST", "/api/export?format=dxf", strings.NewReader(fc)))
	if w.Code != 400 {
		t.Fatalf("format tidak dikenal harus 400, dapat %d", w.Code)
	}
}

type denyGate struct{}

func (denyGate) Consume(*http.Request, DownloadInfo) (func(), error) {
	return nil, &GateError{Status: 402, Code: "upgrade_required", Message: "perlu akses penuh", Extra: map[string]any{"reason": "area_limit"}}
}

func TestGateBlocksConvertAndExport(t *testing.T) {
	h := (&Server{Gate: denyGate{}}).Handler()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/export/shp", strings.NewReader(fc)))
	if w.Code != 402 || !strings.Contains(w.Body.String(), `"reason":"area_limit"`) {
		t.Fatalf("gate export: %d %s", w.Code, w.Body)
	}
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	part, _ := mw.CreateFormFile("file", "lokasi.geojson")
	part.Write([]byte(fc))
	mw.Close()
	req := httptest.NewRequest("POST", "/api/convert", &b)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 402 {
		t.Fatalf("gate convert: %d %s", w.Code, w.Body)
	}
	if GeometryHash(nil) == "" {
		t.Fatal("hash kosong")
	}
}
