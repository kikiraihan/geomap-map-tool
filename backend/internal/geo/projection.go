package geo

import "math"

var inf = math.Inf(1)

const (
	// EarthRadius radius bola yang dipakai Web Mercator (Auxiliary Sphere) dan perhitungan luas.
	EarthRadius = 6378137.0
	// MaxMercatorLat batas lintang Web Mercator.
	MaxMercatorLat = 85.05112878
)

// PRJ4326 adalah isi file .prj (ESRI WKT) untuk GCS WGS 1984.
const PRJ4326 = `GEOGCS["GCS_WGS_1984",DATUM["D_WGS_1984",SPHEROID["WGS_1984",6378137.0,298.257223563]],PRIMEM["Greenwich",0.0],UNIT["Degree",0.0174532925199433]]`

// PRJ3857 adalah isi file .prj (ESRI WKT) untuk WGS 1984 Web Mercator Auxiliary Sphere,
// sistem koordinat yang dipakai pada unggah poligon KKPR di OSS RBA.
const PRJ3857 = `PROJCS["WGS_1984_Web_Mercator_Auxiliary_Sphere",GEOGCS["GCS_WGS_1984",DATUM["D_WGS_1984",SPHEROID["WGS_1984",6378137.0,298.257223563]],PRIMEM["Greenwich",0.0],UNIT["Degree",0.0174532925199433]],PROJECTION["Mercator_Auxiliary_Sphere"],PARAMETER["False_Easting",0.0],PARAMETER["False_Northing",0.0],PARAMETER["Central_Meridian",0.0],PARAMETER["Standard_Parallel_1",0.0],PARAMETER["Auxiliary_Sphere_Type",0.0],UNIT["Meter",1.0]]`

// ToMercator mengubah [lon, lat] WGS 84 menjadi [x, y] meter EPSG:3857.
func ToMercator(p Point) Point {
	lat := math.Max(-MaxMercatorLat, math.Min(MaxMercatorLat, p[1]))
	x := EarthRadius * p[0] * math.Pi / 180
	y := EarthRadius * math.Log(math.Tan(math.Pi/4+lat*math.Pi/360))
	return Point{x, y}
}

// FromMercator mengubah [x, y] meter EPSG:3857 menjadi [lon, lat] WGS 84.
func FromMercator(p Point) Point {
	lon := p[0] / EarthRadius * 180 / math.Pi
	lat := (2*math.Atan(math.Exp(p[1]/EarthRadius)) - math.Pi/2) * 180 / math.Pi
	return Point{lon, lat}
}

// TransformFeature menerapkan fungsi transformasi ke semua titik dan mengembalikan salinan baru.
func TransformFeature(f Feature, fn func(Point) Point) Feature {
	out := f
	out.Polygons = make([]Polygon, len(f.Polygons))
	for i, p := range f.Polygons {
		np := make(Polygon, len(p))
		for j, r := range p {
			nr := make(Ring, len(r))
			for k, pt := range r {
				nr[k] = fn(pt)
			}
			np[j] = nr
		}
		out.Polygons[i] = np
	}
	return out
}
