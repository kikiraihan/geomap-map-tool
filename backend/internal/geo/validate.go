package geo

import (
	"fmt"
	"math"
)

// Batas kasar wilayah Indonesia (termasuk perairan) dalam derajat.
var IndonesiaBBox = BBox{94.0, -11.5, 141.5, 6.5}

// MaxReasonableAreaHa batas luas yang memicu peringatan.
const MaxReasonableAreaHa = 100000.0

// Issue satu temuan validasi.
type Issue struct {
	Code    string      `json:"code"`
	Message string      `json:"message"`
	Feature int         `json:"feature"`
	Polygon int         `json:"polygon"`
	Ring    int         `json:"ring"`
	Point   *[2]float64 `json:"point,omitempty"`
}

// FeatureStat ringkasan ukuran per feature.
type FeatureStat struct {
	Index      int     `json:"index"`
	Name       string  `json:"name"`
	AreaM2     float64 `json:"area_m2"`
	AreaHa     float64 `json:"area_ha"`
	PerimeterM float64 `json:"perimeter_m"`
	Vertices   int     `json:"vertices"`
	Parts      int     `json:"parts"`
	Centroid   Point   `json:"centroid"`
	BBox       BBox    `json:"bbox"`
}

// Report hasil validasi.
type Report struct {
	Valid       bool          `json:"valid"`
	Errors      []Issue       `json:"errors"`
	Warnings    []Issue       `json:"warnings"`
	Features    []FeatureStat `json:"features"`
	TotalAreaM2 float64       `json:"total_area_m2"`
	TotalAreaHa float64       `json:"total_area_ha"`
}

const eps = 1e-12

// CleanRing menghapus titik duplikat berurutan, menutup ring bila belum tertutup.
// Mengembalikan ring baru dan jumlah titik duplikat yang dibuang.
func CleanRing(r Ring) (Ring, int) {
	out := make(Ring, 0, len(r)+1)
	removed := 0
	for _, p := range r {
		if len(out) > 0 && samePoint(out[len(out)-1], p) {
			removed++
			continue
		}
		out = append(out, p)
	}
	if len(out) > 0 && !samePoint(out[0], out[len(out)-1]) {
		out = append(out, out[0])
	} else if len(out) > 1 {
		out[len(out)-1] = out[0] // pastikan identik persis
	}
	return out, removed
}

func samePoint(a, b Point) bool {
	return math.Abs(a[0]-b[0]) < 1e-11 && math.Abs(a[1]-b[1]) < 1e-11
}

// Normalize membersihkan semua ring dan mengatur orientasi standar ESRI:
// ring luar searah jarum jam (CW), lubang berlawanan jarum jam (CCW).
func Normalize(f Feature) Feature {
	out := f
	out.Polygons = make([]Polygon, 0, len(f.Polygons))
	for _, p := range f.Polygons {
		np := make(Polygon, 0, len(p))
		for j, r := range p {
			c, _ := CleanRing(r)
			if len(c) < 4 {
				continue
			}
			if j == 0 && !IsClockwise(c) {
				c = Reverse(c)
			}
			if j > 0 && IsClockwise(c) {
				c = Reverse(c)
			}
			np = append(np, c)
		}
		if len(np) > 0 {
			out.Polygons = append(out.Polygons, np)
		}
	}
	return out
}

// Validate memeriksa daftar feature lon/lat (WGS 84) sesuai aturan umum KKPR.
func Validate(features []Feature) Report {
	rep := Report{Errors: []Issue{}, Warnings: []Issue{}, Features: []FeatureStat{}}
	addErr := func(i Issue) { rep.Errors = append(rep.Errors, i) }
	addWarn := func(i Issue) { rep.Warnings = append(rep.Warnings, i) }

	if len(features) == 0 {
		addErr(Issue{Code: "EMPTY", Message: "Belum ada poligon. Gambar atau impor poligon terlebih dahulu.", Feature: -1})
	}

	polyCount := 0
	for fi, f := range features {
		if len(f.Polygons) == 0 {
			addErr(Issue{Code: "NO_GEOMETRY", Message: fmt.Sprintf("Fitur #%d tidak memiliki geometri poligon.", fi+1), Feature: fi})
			continue
		}
		vertices := 0
		for pi, p := range f.Polygons {
			polyCount++
			if len(p) == 0 {
				addErr(Issue{Code: "NO_RING", Message: fmt.Sprintf("Fitur #%d bagian %d tidak memiliki ring.", fi+1, pi+1), Feature: fi, Polygon: pi})
				continue
			}
			for ri, r := range p {
				label := "batas luar"
				if ri > 0 {
					label = fmt.Sprintf("lubang %d", ri)
				}
				// koordinat valid
				bad := false
				for _, pt := range r {
					if math.IsNaN(pt[0]) || math.IsNaN(pt[1]) || math.IsInf(pt[0], 0) || math.IsInf(pt[1], 0) ||
						pt[0] < -180 || pt[0] > 180 || pt[1] < -MaxMercatorLat || pt[1] > MaxMercatorLat {
						pp := [2]float64(pt)
						addErr(Issue{Code: "INVALID_COORD", Message: fmt.Sprintf("Fitur #%d (%s): koordinat tidak valid (%.6f, %.6f). Pastikan format Lintang/Bujur benar.", fi+1, label, pt[1], pt[0]), Feature: fi, Polygon: pi, Ring: ri, Point: &pp})
						bad = true
						break
					}
				}
				if bad {
					continue
				}
				c, dup := CleanRing(r)
				if dup > 0 {
					addWarn(Issue{Code: "DUPLICATE_POINTS", Message: fmt.Sprintf("Fitur #%d (%s): %d titik duplikat berurutan akan dihapus otomatis.", fi+1, label, dup), Feature: fi, Polygon: pi, Ring: ri})
				}
				if len(r) > 0 && !samePoint(r[0], r[len(r)-1]) {
					addWarn(Issue{Code: "NOT_CLOSED", Message: fmt.Sprintf("Fitur #%d (%s): ring belum tertutup, akan ditutup otomatis.", fi+1, label), Feature: fi, Polygon: pi, Ring: ri})
				}
				if len(c) < 4 {
					addErr(Issue{Code: "TOO_FEW_POINTS", Message: fmt.Sprintf("Fitur #%d (%s): minimal 3 titik sudut yang berbeda.", fi+1, label), Feature: fi, Polygon: pi, Ring: ri})
					continue
				}
				vertices += len(c) - 1
				if pt, ok := SelfIntersection(c); ok {
					pp := [2]float64(pt)
					addErr(Issue{Code: "SELF_INTERSECTION", Message: fmt.Sprintf("Fitur #%d (%s): garis batas saling berpotongan (self-intersection) di sekitar %.6f, %.6f. Perbaiki urutan titik.", fi+1, label, pt[1], pt[0]), Feature: fi, Polygon: pi, Ring: ri, Point: &pp})
					continue
				}
				if RingGeodesicArea(c) < 1 {
					addErr(Issue{Code: "ZERO_AREA", Message: fmt.Sprintf("Fitur #%d (%s): luas hampir nol (titik segaris/bertumpuk).", fi+1, label), Feature: fi, Polygon: pi, Ring: ri})
					continue
				}
				if ri > 0 {
					c0, _ := CleanRing(p[0])
					for _, hp := range c[:len(c)-1] {
						if !PointInRing(hp, c0) {
							pp := [2]float64(hp)
							addErr(Issue{Code: "HOLE_OUTSIDE", Message: fmt.Sprintf("Fitur #%d: lubang %d berada di luar batas luar.", fi+1, ri), Feature: fi, Polygon: pi, Ring: ri, Point: &pp})
							break
						}
					}
				}
			}
		}

		b := f.Bounds()
		if !b.IsEmpty() && (b[0] < IndonesiaBBox[0] || b[2] > IndonesiaBBox[2] || b[1] < IndonesiaBBox[1] || b[3] > IndonesiaBBox[3]) {
			addWarn(Issue{Code: "OUTSIDE_INDONESIA", Message: fmt.Sprintf("Fitur #%d berada (sebagian) di luar wilayah Indonesia. Periksa kembali apakah Lintang dan Bujur tertukar.", fi+1), Feature: fi})
		}

		area := FeatureGeodesicArea(Normalize(f))
		ha := area / 10000
		if ha > MaxReasonableAreaHa {
			addWarn(Issue{Code: "AREA_TOO_LARGE", Message: fmt.Sprintf("Fitur #%d memiliki luas %.2f ha, sangat besar untuk satu lokasi usaha. Pastikan sudah benar.", fi+1, ha), Feature: fi})
		}
		rep.Features = append(rep.Features, FeatureStat{
			Index:      fi,
			Name:       f.Name,
			AreaM2:     round(area, 2),
			AreaHa:     round(ha, 4),
			PerimeterM: round(FeaturePerimeter(f), 2),
			Vertices:   vertices,
			Parts:      len(f.Polygons),
			Centroid:   Centroid(f),
			BBox:       b,
		})
		rep.TotalAreaM2 += area
	}
	if polyCount > 1 {
		addWarn(Issue{Code: "MULTIPLE_POLYGONS", Message: fmt.Sprintf("Terdapat %d poligon. Umumnya OSS RBA meminta 1 poligon per lokasi usaha; pastikan sesuai kebutuhan.", polyCount), Feature: -1})
	}
	rep.TotalAreaHa = round(rep.TotalAreaM2/10000, 4)
	rep.TotalAreaM2 = round(rep.TotalAreaM2, 2)
	rep.Valid = len(rep.Errors) == 0
	return rep
}

func round(v float64, d int) float64 {
	p := math.Pow(10, float64(d))
	return math.Round(v*p) / p
}

// SelfIntersection mencari perpotongan antar segmen tak bertetangga pada ring tertutup.
func SelfIntersection(r Ring) (Point, bool) {
	n := len(r) - 1 // jumlah segmen
	for i := 0; i < n; i++ {
		a1, a2 := r[i], r[i+1]
		for j := i + 1; j < n; j++ {
			// lewati segmen bertetangga
			if j == i+1 || (i == 0 && j == n-1) {
				if collinearOverlap(a1, a2, r[j], r[j+1]) {
					return r[j], true
				}
				continue
			}
			if pt, ok := segIntersect(a1, a2, r[j], r[j+1]); ok {
				return pt, true
			}
		}
	}
	return Point{}, false
}

func cross(o, a, b Point) float64 {
	return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0])
}

func onSegment(p, q, r Point) bool {
	return math.Min(p[0], r[0])-eps <= q[0] && q[0] <= math.Max(p[0], r[0])+eps &&
		math.Min(p[1], r[1])-eps <= q[1] && q[1] <= math.Max(p[1], r[1])+eps
}

func segIntersect(p1, p2, p3, p4 Point) (Point, bool) {
	d1 := cross(p3, p4, p1)
	d2 := cross(p3, p4, p2)
	d3 := cross(p1, p2, p3)
	d4 := cross(p1, p2, p4)
	if ((d1 > eps && d2 < -eps) || (d1 < -eps && d2 > eps)) && ((d3 > eps && d4 < -eps) || (d3 < -eps && d4 > eps)) {
		t := d1 / (d1 - d2)
		return Point{p1[0] + t*(p2[0]-p1[0]), p1[1] + t*(p2[1]-p1[1])}, true
	}
	if math.Abs(d1) <= eps && onSegment(p3, p1, p4) {
		return p1, true
	}
	if math.Abs(d2) <= eps && onSegment(p3, p2, p4) {
		return p2, true
	}
	if math.Abs(d3) <= eps && onSegment(p1, p3, p2) {
		return p3, true
	}
	if math.Abs(d4) <= eps && onSegment(p1, p4, p2) {
		return p4, true
	}
	return Point{}, false
}

// collinearOverlap mendeteksi dua segmen bertetangga yang berbalik arah (spike) di garis yang sama.
func collinearOverlap(a1, a2, b1, b2 Point) bool {
	if math.Abs(cross(a1, a2, b1)) > eps || math.Abs(cross(a1, a2, b2)) > eps {
		return false
	}
	// segmen bertetangga berbagi satu titik; overlap bila arah berlawanan
	dax, day := a2[0]-a1[0], a2[1]-a1[1]
	dbx, dby := b2[0]-b1[0], b2[1]-b1[1]
	return dax*dbx+day*dby < 0
}
