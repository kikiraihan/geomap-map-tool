package geo

import "math"

func rad(d float64) float64 { return d * math.Pi / 180 }

// RingGeodesicArea menghitung luas (m², selalu positif) ring lon/lat pada bola
// dengan radius EarthRadius. Algoritma sama dengan @turf/area sehingga hasil
// di frontend dan backend konsisten.
func RingGeodesicArea(r Ring) float64 {
	n := len(r)
	if n < 3 {
		return 0
	}
	total := 0.0
	for i := 0; i < n; i++ {
		var lo, mi, up Point
		switch i {
		case n - 2:
			lo, mi, up = r[n-2], r[n-1], r[0]
		case n - 1:
			lo, mi, up = r[n-1], r[0], r[1]
		default:
			lo, mi, up = r[i], r[i+1], r[i+2]
		}
		total += (rad(up[0]) - rad(lo[0])) * math.Sin(rad(mi[1]))
	}
	return math.Abs(total * EarthRadius * EarthRadius / 2)
}

// PolygonGeodesicArea = luas ring luar dikurangi lubang (m²).
func PolygonGeodesicArea(p Polygon) float64 {
	if len(p) == 0 {
		return 0
	}
	a := RingGeodesicArea(p[0])
	for _, h := range p[1:] {
		a -= RingGeodesicArea(h)
	}
	return math.Max(a, 0)
}

// FeatureGeodesicArea total luas (m²) semua poligon pada feature lon/lat.
func FeatureGeodesicArea(f Feature) float64 {
	a := 0.0
	for _, p := range f.Polygons {
		a += PolygonGeodesicArea(p)
	}
	return a
}

// Haversine jarak dua titik lon/lat dalam meter.
func Haversine(a, b Point) float64 {
	dLat := rad(b[1] - a[1])
	dLon := rad(b[0] - a[0])
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(rad(a[1]))*math.Cos(rad(b[1]))*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * EarthRadius * math.Asin(math.Min(1, math.Sqrt(h)))
}

// FeaturePerimeter keliling (m) dari ring luar semua poligon.
func FeaturePerimeter(f Feature) float64 {
	t := 0.0
	for _, p := range f.Polygons {
		if len(p) == 0 {
			continue
		}
		r := p[0]
		for i := 1; i < len(r); i++ {
			t += Haversine(r[i-1], r[i])
		}
	}
	return t
}

// SignedArea luas planar bertanda (shoelace). Positif = berlawanan jarum jam (CCW).
func SignedArea(r Ring) float64 {
	s := 0.0
	for i := 0; i+1 < len(r); i++ {
		s += r[i][0]*r[i+1][1] - r[i+1][0]*r[i][1]
	}
	return s / 2
}

// IsClockwise true bila ring searah jarum jam.
func IsClockwise(r Ring) bool { return SignedArea(r) < 0 }

// Reverse membalik urutan titik ring (salinan baru).
func Reverse(r Ring) Ring {
	out := make(Ring, len(r))
	for i := range r {
		out[i] = r[len(r)-1-i]
	}
	return out
}

// Centroid titik tengah sederhana (rata-rata vertex ring luar poligon pertama, tanpa titik penutup).
func Centroid(f Feature) Point {
	if len(f.Polygons) == 0 || len(f.Polygons[0]) == 0 {
		return Point{}
	}
	r := f.Polygons[0][0]
	n := len(r)
	if n > 1 && r[0] == r[n-1] {
		n--
	}
	var c Point
	for i := 0; i < n; i++ {
		c[0] += r[i][0]
		c[1] += r[i][1]
	}
	if n > 0 {
		c[0] /= float64(n)
		c[1] /= float64(n)
	}
	return c
}

// PointInRing uji titik di dalam ring (ray casting).
func PointInRing(pt Point, r Ring) bool {
	in := false
	for i, j := 0, len(r)-1; i < len(r); j, i = i, i+1 {
		xi, yi := r[i][0], r[i][1]
		xj, yj := r[j][0], r[j][1]
		if (yi > pt[1]) != (yj > pt[1]) && pt[0] < (xj-xi)*(pt[1]-yi)/(yj-yi)+xi {
			in = !in
		}
	}
	return in
}
