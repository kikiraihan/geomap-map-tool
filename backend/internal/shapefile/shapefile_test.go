package shapefile

import (
	"bytes"
	"math"
	"os"
	"strconv"
	"testing"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/geo"
)

var sample = []geo.Feature{{
	Name:        "Lokasi Usaha Contoh — Jalan Merdeka",
	Description: "Uji karakter UTF-8: ñ é",
	Polygons: []geo.Polygon{{
		// sengaja CCW dan belum tertutup
		geo.Ring{{106.8270, -6.1759}, {106.8279, -6.1759}, {106.8279, -6.1750}, {106.8270, -6.1750}},
		// lubang
		geo.Ring{{106.8273, -6.1756}, {106.8273, -6.1753}, {106.8276, -6.1753}, {106.8276, -6.1756}, {106.8273, -6.1756}},
	}},
}}

func TestRoundTrip3857(t *testing.T) {
	files, err := Write(sample, CRS3857)
	if err != nil {
		t.Fatal(err)
	}
	if len(files.SHP)%2 != 0 || len(files.SHX) != 108 {
		t.Fatalf("ukuran file aneh shp=%d shx=%d", len(files.SHP), len(files.SHX))
	}
	got, err := Read(files.SHP, files.DBF, string(files.PRJ))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0].Polygons) != 1 || len(got[0].Polygons[0]) != 2 {
		t.Fatalf("struktur tidak sesuai: %+v", got)
	}
	outer := got[0].Polygons[0][0]
	if !geo.IsClockwise(outer) {
		t.Fatal("ring luar harus CW")
	}
	if len(outer) != 5 {
		t.Fatalf("ring luar harus 5 titik (tertutup), dapat %d", len(outer))
	}
	for _, p := range outer {
		if math.Abs(p[0]-106.8274) > 0.001 || math.Abs(p[1]+6.1755) > 0.001 {
			t.Fatalf("koordinat salah setelah inverse proyeksi: %v", p)
		}
	}
	if got[0].Name != sample[0].Name {
		t.Fatalf("nama tidak sesuai: %q", got[0].Name)
	}
	if ParseLuas(got[0].Props["LUAS_M2"]) < 8000 {
		t.Fatalf("luas tidak tertulis: %v", got[0].Props)
	}
}

func TestZipAnd4326(t *testing.T) {
	files, err := Write(sample, CRS4326)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Zip(&buf, "contoh", files); err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("SHP_OUT_DIR"); dir != "" {
		f3857, _ := Write(sample, CRS3857)
		var b2 bytes.Buffer
		_ = Zip(&b2, "contoh", f3857)
		_ = os.WriteFile(dir+"/contoh_3857.zip", b2.Bytes(), 0o644)
		_ = os.WriteFile(dir+"/contoh_4326.zip", buf.Bytes(), 0o644)
	}
	got, err := ReadZip(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Polygons[0][0][0][0] < 106 || got[0].Polygons[0][0][0][0] > 107 {
		t.Fatalf("4326 harus tetap derajat: %v", got[0].Polygons[0][0][0])
	}
}

func TestWriteErrors(t *testing.T) {
	if _, err := Write(nil, CRS3857); err == nil {
		t.Fatal("harus error bila kosong")
	}
	if _, err := Write(sample, "32750"); err == nil {
		t.Fatal("harus error CRS tidak didukung")
	}
}

func ParseLuas(v any) float64 {
	s, _ := v.(string)
	f, _ := strconv.ParseFloat(s, 64)
	return f
}
