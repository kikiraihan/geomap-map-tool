package geo

import (
	"math"
	"testing"
)

// kotak ±100 m di sekitar Monas, Jakarta
// BigRef luas acuan pyproj untuk kotak 0.01° di Kalimantan.
const BigRef = 1230862.5030677468

var square = Ring{{106.8270, -6.1750}, {106.8279, -6.1750}, {106.8279, -6.1759}, {106.8270, -6.1759}, {106.8270, -6.1750}}

func TestMercatorRoundTrip(t *testing.T) {
	p := Point{106.8272, -6.1754}
	m := ToMercator(p)
	if math.Abs(m[0]-11891949.5) > 5 {
		t.Fatalf("x tidak sesuai: %f", m[0])
	}
	back := FromMercator(m)
	if math.Abs(back[0]-p[0]) > 1e-9 || math.Abs(back[1]-p[1]) > 1e-9 {
		t.Fatalf("round trip gagal: %v", back)
	}
}

func TestArea(t *testing.T) {
	a := RingGeodesicArea(square)
	// acuan: pyproj Geod(ellps="WGS84").polygon_area_perimeter = 9914.0279 m²
	if math.Abs(a-9914.0279) > 0.05 {
		t.Fatalf("luas di luar acuan elipsoid: %f", a)
	}
	// bidang besar ±1 km x 1 km di Kalimantan, acuan pyproj
	big := Ring{{116.0, 0.5}, {116.01, 0.5}, {116.01, 0.49}, {116.0, 0.49}, {116.0, 0.5}}
	if b := RingGeodesicArea(big); math.Abs(b-BigRef)/BigRef > 1e-6 {
		t.Fatalf("luas besar %f, acuan %f", b, BigRef)
	}
}

func TestNormalizeOrientation(t *testing.T) {
	ccw := Reverse(square)
	if IsClockwise(ccw) == IsClockwise(square) {
		t.Fatal("reverse tidak membalik orientasi")
	}
	f := Normalize(Feature{Polygons: []Polygon{{Ring{{0, 0}, {1, 0}, {1, 1}, {0, 1}}}}})
	r := f.Polygons[0][0]
	if !IsClockwise(r) {
		t.Fatal("ring luar harus CW")
	}
	if r[0] != r[len(r)-1] {
		t.Fatal("ring harus tertutup")
	}
}

func TestValidateOK(t *testing.T) {
	rep := Validate([]Feature{{Polygons: []Polygon{{square}}}})
	if !rep.Valid {
		t.Fatalf("seharusnya valid: %+v", rep.Errors)
	}
	if rep.Features[0].Vertices != 4 {
		t.Fatalf("vertex = %d", rep.Features[0].Vertices)
	}
}

func TestValidateSelfIntersection(t *testing.T) {
	bow := Ring{{106.0, -6.0}, {106.01, -6.01}, {106.01, -6.0}, {106.0, -6.01}, {106.0, -6.0}}
	rep := Validate([]Feature{{Polygons: []Polygon{{bow}}}})
	if rep.Valid || rep.Errors[0].Code != "SELF_INTERSECTION" {
		t.Fatalf("bowtie harus error self-intersection: %+v", rep.Errors)
	}
}

func TestValidateErrors(t *testing.T) {
	rep := Validate([]Feature{{Polygons: []Polygon{{Ring{{106, -6}, {106.1, -6}}}}}})
	if rep.Valid || rep.Errors[0].Code != "TOO_FEW_POINTS" {
		t.Fatalf("harus TOO_FEW_POINTS: %+v", rep.Errors)
	}
	rep = Validate(nil)
	if rep.Valid {
		t.Fatal("kosong harus invalid")
	}
	// lat/lon tertukar -> di luar Indonesia
	swapped := Ring{{-6.175, 106.827}, {-6.175, 106.828}, {-6.176, 106.828}, {-6.175, 106.827}}
	rep = Validate([]Feature{{Polygons: []Polygon{{swapped}}}})
	if rep.Valid {
		t.Fatal("lat 106 harus invalid")
	}
	// spike
	spike := Ring{{106, -6}, {106.01, -6}, {106.02, -6}, {106.015, -6}, {106.01, -6.01}, {106, -6}}
	rep = Validate([]Feature{{Polygons: []Polygon{{spike}}}})
	if rep.Valid {
		t.Fatal("spike harus invalid")
	}
}

func TestValidateWarnings(t *testing.T) {
	open := square[:4]
	rep := Validate([]Feature{{Polygons: []Polygon{{open}}}, {Polygons: []Polygon{{square}}}})
	if !rep.Valid {
		t.Fatalf("ring terbuka seharusnya hanya peringatan: %+v", rep.Errors)
	}
	codes := map[string]bool{}
	for _, w := range rep.Warnings {
		codes[w.Code] = true
	}
	if !codes["NOT_CLOSED"] || !codes["MULTIPLE_POLYGONS"] {
		t.Fatalf("peringatan kurang: %+v", rep.Warnings)
	}
}
