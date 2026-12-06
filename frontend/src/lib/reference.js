// Lapisan referensi untuk "magnet": batas persil dari server (/api/parcels) dan/atau file
// referensi yang diimpor pengguna. Titik yang digambar menempel ke sudut/garis lapisan ini
// (snapping Geoman); tahan Alt atau geser kursor menjauh untuk melepas.
import { reactive, watch } from 'vue'

const KEY = 'geomap-reference-v1'

function load() {
  try {
    return JSON.parse(localStorage.getItem(KEY) || 'null') || {}
  } catch {
    return {}
  }
}

const saved = load()

export const reference = reactive({
  magnet: saved.magnet !== false, // default aktif
  parcels: !!saved.parcels, // tampilkan batas persil server
  imported: saved.imported || null, // GeoJSON FeatureCollection referensi milik pengguna
  importedName: saved.importedName || '',
  status: '', // pesan kecil di peta (mis. "perbesar peta")
  rev: 0,
})

watch(
  () => [reference.magnet, reference.parcels, reference.imported, reference.importedName],
  () => {
    try {
      const data = { magnet: reference.magnet, parcels: reference.parcels, importedName: reference.importedName, imported: reference.imported }
      let raw = JSON.stringify(data)
      if (raw.length > 2_000_000) raw = JSON.stringify({ ...data, imported: null, importedName: '' }) // terlalu besar untuk disimpan
      localStorage.setItem(KEY, raw)
    } catch {
      /* kuota penuh */
    }
  },
)

export function setImportedReference(fc, name) {
  reference.imported = fc
  reference.importedName = name
  reference.rev++
}

export function clearImportedReference() {
  reference.imported = null
  reference.importedName = ''
  reference.rev++
}

/** Petak bbox [minx,miny,maxx,maxy] berukuran deg×deg yang menutupi bounds (maks `limit`). */
export function tilesFor(bounds, deg, limit = 24) {
  const [w, s, e, n] = bounds
  const x0 = Math.floor(w / deg)
  const x1 = Math.floor(e / deg)
  const y0 = Math.floor(s / deg)
  const y1 = Math.floor(n / deg)
  if ((x1 - x0 + 1) * (y1 - y0 + 1) > limit) return null
  const out = []
  for (let x = x0; x <= x1; x++) {
    for (let y = y0; y <= y1; y++) {
      const r = (v) => Math.round(v * 1e6) / 1e6
      out.push({ key: `${x}:${y}`, bbox: [r(x * deg), r(y * deg), r((x + 1) * deg), r((y + 1) * deg)] })
    }
  }
  return out
}
