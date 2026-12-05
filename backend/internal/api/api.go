// Package api menyediakan HTTP handler untuk validasi, ekspor shapefile,
// impor file (KML/KMZ/GeoJSON/SHP zip), konversi, dan penyajian frontend.
package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/geo"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/geojson"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/kml"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/shapefile"
)

// MaxUpload batas ukuran unggahan / body (20 MB).
const MaxUpload = 20 << 20

// Server konfigurasi handler.
type Server struct {
	StaticDir string // folder hasil build frontend (opsional)
}

// Handler membangun router HTTP.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	mux.HandleFunc("POST /api/validate", s.handleValidate)
	mux.HandleFunc("POST /api/export/shp", s.handleExport)
	mux.HandleFunc("POST /api/import", s.handleImport)
	mux.HandleFunc("POST /api/convert", s.handleConvert)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeErr(w, http.StatusNotFound, "endpoint tidak ditemukan")
	})
	if s.StaticDir != "" {
		mux.Handle("/", spa(s.StaticDir))
	}
	return logging(cors(mux))
}

type importResponse struct {
	Source   string                    `json:"source"`
	GeoJSON  geojson.FeatureCollection `json:"geojson"`
	Warnings []string                  `json:"warnings"`
	Report   geo.Report                `json:"report"`
}

func (s *Server) handleValidate(w http.ResponseWriter, r *http.Request) {
	feats, warns, err := readGeoJSONBody(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	rep := geo.Validate(feats)
	for _, m := range warns {
		rep.Warnings = append(rep.Warnings, geo.Issue{Code: "INPUT", Message: m, Feature: -1})
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	feats, _, err := readGeoJSONBody(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.sendShapefile(w, r, feats, r.URL.Query().Get("name"))
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	feats, warns, src, err := readUpload(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if warns == nil {
		warns = []string{}
	}
	writeJSON(w, http.StatusOK, importResponse{
		Source:   src,
		GeoJSON:  geojson.FromFeatures(feats),
		Warnings: warns,
		Report:   geo.Validate(feats),
	})
}

func (s *Server) handleConvert(w http.ResponseWriter, r *http.Request) {
	feats, _, src, err := readUpload(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	name := r.URL.Query().Get("name")
	if name == "" {
		name = strings.TrimSuffix(src, filepath.Ext(src))
	}
	s.sendShapefile(w, r, feats, name)
}

// sendShapefile memvalidasi lalu mengirim zip shapefile. Bila tidak valid -> 422 + laporan.
func (s *Server) sendShapefile(w http.ResponseWriter, r *http.Request, feats []geo.Feature, name string) {
	rep := geo.Validate(feats)
	if !rep.Valid && r.URL.Query().Get("force") != "1" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":  "Poligon belum valid. Perbaiki kesalahan berikut sebelum mengunduh.",
			"report": rep,
		})
		return
	}
	crs := r.URL.Query().Get("crs")
	files, err := shapefile.Write(feats, crs)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if name == "" && len(feats) > 0 {
		name = feats[0].Name
	}
	base := SafeName(name)
	var buf bytes.Buffer
	if err := shapefile.Zip(&buf, base, files); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal membuat zip")
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.zip"`, base))
	w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition")
	_, _ = w.Write(buf.Bytes())
}

var unsafeChars = regexp.MustCompile(`[^a-z0-9_-]+`)

// SafeName membuat nama file aman: huruf kecil, angka, garis bawah.
func SafeName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = unsafeChars.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_-")
	if len(s) > 50 {
		s = strings.TrimRight(s[:50], "_-")
	}
	if s == "" {
		s = "polygon_kkpr"
	}
	return s
}

func readGeoJSONBody(r *http.Request) ([]geo.Feature, []string, error) {
	b, err := io.ReadAll(io.LimitReader(r.Body, MaxUpload+1))
	if err != nil {
		return nil, nil, errors.New("gagal membaca body")
	}
	if len(b) > MaxUpload {
		return nil, nil, errors.New("data terlalu besar (maks 20 MB)")
	}
	return geojson.Parse(b)
}

// readUpload membaca file multipart "file" dan mem-parsingnya sesuai ekstensi.
func readUpload(r *http.Request) ([]geo.Feature, []string, string, error) {
	r.Body = http.MaxBytesReader(nil, r.Body, MaxUpload+1<<20)
	if err := r.ParseMultipartForm(MaxUpload); err != nil {
		return nil, nil, "", errors.New("unggahan tidak valid atau terlalu besar (maks 20 MB)")
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		return nil, nil, "", errors.New("field 'file' wajib diisi")
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, nil, "", errors.New("gagal membaca file")
	}
	name := path.Base(strings.ReplaceAll(hdr.Filename, "\\", "/"))
	ext := strings.ToLower(filepath.Ext(name))
	var feats []geo.Feature
	var warns []string
	switch ext {
	case ".kml":
		res, err := kml.Parse(data)
		if err != nil {
			return nil, nil, name, err
		}
		feats, warns = res.Features, res.Warnings
	case ".kmz":
		res, err := kml.ParseKMZ(data)
		if err != nil {
			return nil, nil, name, err
		}
		feats, warns = res.Features, res.Warnings
	case ".geojson", ".json":
		feats, warns, err = geojson.Parse(data)
		if err != nil {
			return nil, nil, name, err
		}
	case ".zip":
		feats, err = shapefile.ReadZip(data)
		if err != nil {
			return nil, nil, name, err
		}
	default:
		return nil, nil, name, fmt.Errorf("format %q tidak didukung. Gunakan .kml, .kmz, .geojson, .json, atau .zip (shapefile)", ext)
	}
	if len(feats) == 0 {
		return nil, nil, name, errors.New("tidak ditemukan poligon di dalam file")
	}
	return feats, warns, name, nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s", r.Method, r.URL.Path)
		}
		next.ServeHTTP(w, r)
	})
}

// spa menyajikan file statis; path yang tidak ada diarahkan ke index.html (Vue Router history mode).
func spa(dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := filepath.Join(dir, filepath.FromSlash(path.Clean("/"+r.URL.Path)))
		if st, err := os.Stat(p); err != nil || st.IsDir() && r.URL.Path != "/" {
			http.ServeFile(w, r, filepath.Join(dir, "index.html"))
			return
		}
		fs.ServeHTTP(w, r)
	})
}
