// Package api menyediakan HTTP handler untuk validasi, ekspor shapefile,
// impor file (KML/KMZ/GeoJSON/SHP zip), konversi, dan penyajian frontend.
package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	"strconv"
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

	// Gate memeriksa & mencatat setiap unduhan (paket gratis / akses penuh). nil = tanpa
	// batas (mode pengembangan tanpa database dan unit test).
	Gate Gate
	// Routes menambah route lain (akun, pembayaran, lapisan persil) ke router yang sama.
	Routes func(mux *http.ServeMux)
	// Middleware membungkus seluruh handler (mis. membaca sesi login dari cookie).
	Middleware func(http.Handler) http.Handler
	// Ready dipanggil /api/health (mis. ping database); nil = selalu sehat.
	Ready func(ctx context.Context) error
}

// DownloadInfo ringkasan satu permintaan unduhan, untuk diperiksa Gate.
type DownloadInfo struct {
	Format   string  // shp | kml | geojson | csv
	AreaM2   float64 // total luas elipsoid semua feature
	Features int
	Hash     string // sidik jari geometri (poligon sama = hash sama)
}

// Gate memutuskan apakah unduhan boleh dilayani. Bila boleh, unduhan langsung dicatat dan
// undo dipanggil bila file ternyata gagal dibuat (supaya kuota tidak terpakai percuma).
type Gate interface {
	Consume(r *http.Request, d DownloadInfo) (undo func(), err error)
}

// GateError penolakan dari Gate (401 belum masuk / 402 perlu akses penuh).
type GateError struct {
	Status  int
	Code    string
	Message string
	Extra   map[string]any
}

func (e *GateError) Error() string { return e.Message }

// Handler membangun router HTTP.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		if s.Ready != nil {
			if err := s.Ready(r.Context()); err != nil {
				writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "error", "error": "database tidak siap"})
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	mux.HandleFunc("POST /api/validate", s.handleValidate)
	mux.HandleFunc("POST /api/export/shp", s.handleExport)
	mux.HandleFunc("POST /api/export", s.handleExport)
	mux.HandleFunc("POST /api/import", s.handleImport)
	mux.HandleFunc("POST /api/convert", s.handleConvert)
	if s.Routes != nil {
		s.Routes(mux)
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeErr(w, http.StatusNotFound, "endpoint tidak ditemukan")
	})
	if s.StaticDir != "" {
		mux.Handle("/", spa(s.StaticDir))
	}
	var h http.Handler = mux
	if s.Middleware != nil {
		h = s.Middleware(h)
	}
	return logging(cors(h))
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
	format := "shp"
	if strings.HasSuffix(r.URL.Path, "/api/export") {
		format = strings.ToLower(r.URL.Query().Get("format"))
	}
	s.sendExport(w, r, feats, r.URL.Query().Get("name"), format)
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
	s.sendExport(w, r, feats, name, "shp")
}

// sendExport memvalidasi, memeriksa batas paket (Gate), lalu mengirim file.
// Bila tidak valid -> 422 + laporan (tidak memakai kuota). Format: shp (zip), kml, geojson, csv.
func (s *Server) sendExport(w http.ResponseWriter, r *http.Request, feats []geo.Feature, name, format string) {
	switch format {
	case "shp", "kml", "geojson", "csv":
	default:
		writeErr(w, http.StatusBadRequest, "format harus shp, kml, geojson, atau csv")
		return
	}
	rep := geo.Validate(feats)
	// force=1 (unduh walau tidak valid) hanya untuk shapefile, sama seperti sebelumnya.
	if !rep.Valid && (format != "shp" || r.URL.Query().Get("force") != "1") {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":  "Poligon belum valid. Perbaiki kesalahan berikut sebelum mengunduh.",
			"report": rep,
		})
		return
	}
	undo := func() {}
	if s.Gate != nil {
		var err error
		undo, err = s.Gate.Consume(r, DownloadInfo{Format: format, AreaM2: rep.TotalAreaM2, Features: len(feats), Hash: GeometryHash(feats)})
		if err != nil {
			var ge *GateError
			if errors.As(err, &ge) {
				body := map[string]any{"error": ge.Message, "code": ge.Code}
				for k, v := range ge.Extra {
					body[k] = v
				}
				writeJSON(w, ge.Status, body)
				return
			}
			log.Printf("gate: %v", err)
			writeErr(w, http.StatusInternalServerError, "gagal memeriksa paket akun, coba lagi")
			return
		}
	}
	if name == "" && len(feats) > 0 {
		name = feats[0].Name
	}
	base := SafeName(name)
	var body []byte
	var ctype, fname string
	switch format {
	case "shp":
		crs := r.URL.Query().Get("crs")
		files, err := shapefile.Write(feats, crs)
		if err != nil {
			undo()
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		var buf bytes.Buffer
		if err := shapefile.Zip(&buf, base, files); err != nil {
			undo()
			writeErr(w, http.StatusInternalServerError, "gagal membuat zip")
			return
		}
		body, ctype, fname = buf.Bytes(), "application/zip", base+".zip"
	case "kml":
		body, ctype, fname = kml.Write(rfcOriented(feats), "Poligon KKPR"), "application/vnd.google-earth.kml+xml", base+".kml"
	case "geojson":
		body, _ = json.MarshalIndent(geojson.FromFeatures(rfcOriented(feats)), "", "  ")
		ctype, fname = "application/geo+json", base+".geojson"
	case "csv":
		body, ctype, fname = coordinateCSV(cleaned(feats)), "text/csv; charset=utf-8", base+"_koordinat.csv"
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fname))
	w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition")
	_, _ = w.Write(body)
}

// rfcOriented: ring dibersihkan, ring luar berlawanan arah jarum jam dan lubang searah
// (RFC 7946 / KML) — kebalikan orientasi ESRI dari geo.Normalize.
func rfcOriented(feats []geo.Feature) []geo.Feature {
	out := make([]geo.Feature, len(feats))
	for i, f := range feats {
		n := geo.Normalize(f)
		for _, p := range n.Polygons {
			for j := range p {
				p[j] = geo.Reverse(p[j])
			}
		}
		out[i] = n
	}
	return out
}

// cleaned: ring dibersihkan tanpa mengubah urutan titik (nomor titik = tabel koordinat).
func cleaned(feats []geo.Feature) []geo.Feature {
	out := make([]geo.Feature, len(feats))
	for i, f := range feats {
		n := f
		n.Polygons = make([]geo.Polygon, 0, len(f.Polygons))
		for _, p := range f.Polygons {
			np := make(geo.Polygon, 0, len(p))
			for _, r := range p {
				if c, _ := geo.CleanRing(r); len(c) >= 4 {
					np = append(np, c)
				}
			}
			if len(np) > 0 {
				n.Polygons = append(n.Polygons, np)
			}
		}
		out[i] = n
	}
	return out
}

// coordinateCSV: titik ring luar (tanpa titik penutup) per poligon, pemisah titik koma
// (Excel Indonesia). Sama dengan format CSV versi browser sebelumnya.
func coordinateCSV(feats []geo.Feature) []byte {
	var b bytes.Buffer
	b.WriteString("Poligon;Titik;Lintang;Bujur\n")
	for fi, f := range feats {
		label := f.Name
		if label == "" {
			label = strconv.Itoa(fi + 1)
		}
		label = strings.NewReplacer(";", ",", "\n", " ", "\r", " ").Replace(label)
		for _, p := range f.Polygons {
			if len(p) == 0 {
				continue
			}
			ring := p[0]
			if len(ring) > 1 && ring[0] == ring[len(ring)-1] {
				ring = ring[:len(ring)-1]
			}
			for i, pt := range ring {
				fmt.Fprintf(&b, "%s;%d;%.8f;%.8f\n", label, i+1, pt[1], pt[0])
			}
		}
	}
	return b.Bytes()
}

// GeometryHash sidik jari geometri (koordinat dibulatkan 1e-7°, nama/atribut diabaikan):
// mengunduh poligon yang sama dalam format lain tidak dihitung sebagai unduhan baru.
func GeometryHash(feats []geo.Feature) string {
	h := sha256.New()
	for _, f := range feats {
		for _, p := range geo.Normalize(f).Polygons {
			for _, r := range p {
				for _, pt := range r {
					fmt.Fprintf(h, "%.7f,%.7f;", pt[0], pt[1])
				}
				h.Write([]byte{'|'})
			}
			h.Write([]byte{'#'})
		}
		h.Write([]byte{'$'})
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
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
		// Tanpa Allow-Credentials: cookie sesi tidak pernah ikut permintaan lintas origin.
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
