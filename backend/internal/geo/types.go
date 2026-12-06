// Package geo berisi tipe geometri dasar, proyeksi, perhitungan luas,
// dan validasi poligon sesuai kebutuhan unggah KKPR di OSS RBA.
package geo

// Point adalah koordinat [x, y]. Dalam WGS 84 berarti [lon, lat].
type Point [2]float64

// Ring adalah deretan titik. Ring poligon yang valid tertutup (titik awal == titik akhir).
type Ring []Point

// Polygon: ring pertama adalah batas luar, ring berikutnya adalah lubang (hole).
type Polygon []Ring

// Feature adalah satu objek lokasi. Satu feature bisa terdiri dari beberapa
// poligon (multipart) dan akan menjadi satu record shapefile.
type Feature struct {
	Polygons    []Polygon      `json:"-"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Props       map[string]any `json:"properties,omitempty"`
}

// BBox [minX, minY, maxX, maxY].
type BBox [4]float64

// Bounds menghitung bounding box dari semua titik feature.
func (f Feature) Bounds() BBox {
	b := EmptyBBox()
	for _, p := range f.Polygons {
		for _, r := range p {
			for _, pt := range r {
				b = b.Extend(pt)
			}
		}
	}
	return b
}

// EmptyBBox mengembalikan bbox kosong yang siap di-Extend.
func EmptyBBox() BBox {
	return BBox{inf, inf, -inf, -inf}
}

// Extend memperluas bbox agar mencakup pt.
func (b BBox) Extend(pt Point) BBox {
	if pt[0] < b[0] {
		b[0] = pt[0]
	}
	if pt[1] < b[1] {
		b[1] = pt[1]
	}
	if pt[0] > b[2] {
		b[2] = pt[0]
	}
	if pt[1] > b[3] {
		b[3] = pt[1]
	}
	return b
}

// Union menggabungkan dua bbox.
func (b BBox) Union(o BBox) BBox {
	b = b.Extend(Point{o[0], o[1]})
	return b.Extend(Point{o[2], o[3]})
}

// IsEmpty true bila bbox belum berisi titik apa pun.
func (b BBox) IsEmpty() bool { return b[0] > b[2] }
