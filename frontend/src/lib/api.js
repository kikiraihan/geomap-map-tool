// Klien HTTP ke backend Go.
const BASE = import.meta.env?.VITE_API_BASE || ''

async function handle(res) {
  const ct = res.headers.get('content-type') || ''
  if (ct.includes('application/json')) {
    const data = await res.json()
    if (!res.ok) {
      const err = new Error(data.error || `HTTP ${res.status}`)
      err.report = data.report
      err.status = res.status
      throw err
    }
    return data
  }
  if (!res.ok) throw new Error(`HTTP ${res.status}`)
  return res
}

export async function validate(fc) {
  const res = await fetch(`${BASE}/api/validate`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(fc),
  })
  return handle(res)
}

function filenameFrom(res, fallback) {
  const cd = res.headers.get('content-disposition') || ''
  const m = cd.match(/filename="?([^";]+)"?/)
  return m ? m[1] : fallback
}

/** Ekspor shapefile. Mengembalikan { blob, filename }. */
export async function exportShp(fc, { crs = '3857', name = '' } = {}) {
  const q = new URLSearchParams({ crs, name })
  const res = await fetch(`${BASE}/api/export/shp?${q}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(fc),
  })
  await handleNonJsonError(res)
  return { blob: await res.blob(), filename: filenameFrom(res, 'polygon_kkpr.zip') }
}

async function handleNonJsonError(res) {
  if (res.ok) return
  await handle(res)
  throw new Error(`HTTP ${res.status}`)
}

/** Impor file (kml/kmz/geojson/zip) -> { geojson, warnings, report, source } */
export async function importFile(file) {
  const fd = new FormData()
  fd.append('file', file)
  const res = await fetch(`${BASE}/api/import`, { method: 'POST', body: fd })
  return handle(res)
}

/** Konversi file langsung ke shapefile zip. */
export async function convertFile(file, { crs = '3857', name = '' } = {}) {
  const fd = new FormData()
  fd.append('file', file)
  const q = new URLSearchParams({ crs, name })
  const res = await fetch(`${BASE}/api/convert?${q}`, { method: 'POST', body: fd })
  await handleNonJsonError(res)
  return { blob: await res.blob(), filename: filenameFrom(res, 'polygon_kkpr.zip') }
}

/** Geocoding gratis via Nominatim (OpenStreetMap). Maks 1 permintaan/detik. */
export async function searchPlace(q) {
  const url = `https://nominatim.openstreetmap.org/search?format=jsonv2&limit=6&countrycodes=id&accept-language=id&q=${encodeURIComponent(q)}`
  const res = await fetch(url, { headers: { Accept: 'application/json' } })
  if (!res.ok) throw new Error('Pencarian lokasi gagal')
  return res.json()
}
