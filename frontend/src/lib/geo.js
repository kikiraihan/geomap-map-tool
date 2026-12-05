// Perhitungan ukuran dan konversi geometri di sisi browser.
import turfKinks from '@turf/kinks'
import turfLength from '@turf/length'

// Elipsoid WGS 84
const WGS_A = 6378137
const WGS_F = 1 / 298.257223563
const WGS_E2 = WGS_F * (2 - WGS_F)
const WGS_E = Math.sqrt(WGS_E2)
const RAD = Math.PI / 180

/** Fungsi q(φ) proyeksi equal-area elipsoidal (Snyder 1987). */
function authalicQ(phi) {
  const s = Math.sin(phi)
  const es = WGS_E * s
  return (1 - WGS_E2) * (s / (1 - WGS_E2 * s * s) - (1 / (2 * WGS_E)) * Math.log((1 - es) / (1 + es)))
}

/**
 * Luas ring [lng, lat] (m²) pada elipsoid WGS 84 lewat proyeksi Lambert
 * Cylindrical Equal-Area elipsoidal + shoelace. Sama persis dengan backend Go
 * (internal/geo/measure.go) sehingga luas di layar = luas di file .dbf.
 */
export function ringArea(ring) {
  const n = ring.length
  if (n < 3) return 0
  const lon0 = ring[0][0]
  let s = 0
  let px = WGS_A * (ring[n - 1][0] - lon0) * RAD
  let py = (WGS_A * authalicQ(ring[n - 1][1] * RAD)) / 2
  for (let i = 0; i < n; i++) {
    const x = WGS_A * (ring[i][0] - lon0) * RAD
    const y = (WGS_A * authalicQ(ring[i][1] * RAD)) / 2
    s += px * y - x * py
    px = x
    py = y
  }
  return Math.abs(s / 2)
}

/** Luas (m²) geometri GeoJSON Polygon/MultiPolygon (batas luar dikurangi lubang). */
export function areaM2(geometry) {
  if (!geometry || !geometry.coordinates) return 0
  const polys = geometry.type === 'Polygon' ? [geometry.coordinates] : geometry.coordinates
  let total = 0
  for (const p of polys) {
    if (!p?.length) continue
    let a = ringArea(p[0])
    for (const h of p.slice(1)) a -= ringArea(h)
    total += Math.max(0, a)
  }
  return total
}

/** Keliling (m) batas luar. */
export function perimeterM(geometry) {
  if (!geometry) return 0
  const polys = geometry.type === 'Polygon' ? [geometry.coordinates] : geometry.coordinates || []
  let t = 0
  for (const p of polys) {
    if (!p[0]) continue
    t += turfLength({ type: 'Feature', geometry: { type: 'LineString', coordinates: p[0] }, properties: {} }) * 1000
  }
  return t
}

/** Jumlah titik sudut (tanpa titik penutup). */
export function vertexCount(geometry) {
  if (!geometry) return 0
  const polys = geometry.type === 'Polygon' ? [geometry.coordinates] : geometry.coordinates || []
  let n = 0
  for (const p of polys) for (const r of p) n += Math.max(0, r.length - 1)
  return n
}

/** true bila ada perpotongan garis sendiri. */
export function hasKinks(geometry) {
  try {
    return turfKinks({ type: 'Feature', geometry, properties: {} }).features.length > 0
  } catch {
    return false
  }
}

/** Ring luar poligon pertama sebagai array [lat, lng] tanpa titik penutup. */
export function outerRingLatLng(geometry) {
  if (!geometry) return []
  const ring = geometry.type === 'Polygon' ? geometry.coordinates[0] : geometry.coordinates?.[0]?.[0]
  if (!ring) return []
  const pts = ring.map(([lng, lat]) => [lat, lng])
  if (pts.length > 1) {
    const a = pts[0]
    const b = pts[pts.length - 1]
    if (a[0] === b[0] && a[1] === b[1]) pts.pop()
  }
  return pts
}

/** Ganti ring luar poligon pertama dengan titik [lat, lng] (hole & part lain dipertahankan). */
export function replaceOuterRing(geometry, latlngs) {
  const ring = latlngs.map(([lat, lng]) => [lng, lat])
  if (ring.length) ring.push([...ring[0]])
  if (!geometry) return { type: 'Polygon', coordinates: [ring] }
  const g = JSON.parse(JSON.stringify(geometry))
  if (g.type === 'Polygon') g.coordinates[0] = ring
  else g.coordinates[0][0] = ring
  return g
}

/** Buat geometri Polygon dari titik [lat, lng]. */
export function polygonFromLatLngs(latlngs) {
  return replaceOuterRing(null, latlngs)
}

/** true bila geometri memiliki lubang atau lebih dari satu bagian. */
export function isComplex(geometry) {
  if (!geometry) return false
  if (geometry.type === 'MultiPolygon') return geometry.coordinates.length > 1 || geometry.coordinates[0].length > 1
  return geometry.coordinates.length > 1
}

export const fmt = {
  num(v, d = 2) {
    return Number(v || 0).toLocaleString('id-ID', { minimumFractionDigits: d, maximumFractionDigits: d })
  },
  area(m2) {
    return `${fmt.num(m2, 2)} m²`
  },
  ha(m2) {
    return `${fmt.num(m2 / 10000, 4)} ha`
  },
  len(m) {
    return m >= 1000 ? `${fmt.num(m / 1000, 3)} km` : `${fmt.num(m, 2)} m`
  },
}
