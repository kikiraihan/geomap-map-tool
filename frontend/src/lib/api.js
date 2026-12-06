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
      // code: login_required (401) / upgrade_required (402, reason: area_limit | daily_quota)
      err.code = data.code
      err.data = data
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

/**
 * Ekspor lewat server (shp | kml | geojson | csv). Semua unduhan melewati batas paket akun
 * (gratis: 1 poligon/hari & luas < 100 m²). Mengembalikan { blob, filename }.
 */
export async function exportFile(fc, { format = 'shp', crs = '3857', name = '' } = {}) {
  const q = new URLSearchParams({ format, crs, name })
  const res = await fetch(`${BASE}/api/export?${q}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(fc),
  })
  await handleNonJsonError(res)
  return { blob: await res.blob(), filename: filenameFrom(res, `polygon_kkpr.${format === 'shp' ? 'zip' : format}`) }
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

// ---------- akun & pembayaran ----------
async function postJSON(path, body) {
  const res = await fetch(`${BASE}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body ?? {}),
  })
  return handle(res)
}

export const getConfig = () => fetch(`${BASE}/api/config`).then(handle)
export const getMe = () => fetch(`${BASE}/api/me`).then(handle)
export const login = (email, password) => postJSON('/api/auth/login', { email, password })
export const register = (email, password, name) => postJSON('/api/auth/register', { email, password, name })
export const logout = () => postJSON('/api/auth/logout')
export const getPlans = () => fetch(`${BASE}/api/plans`).then(handle)
export const createOrder = (plan) => postJSON('/api/orders', { plan })
export const listOrders = () => fetch(`${BASE}/api/orders`).then(handle)
export const refreshOrder = (id) => postJSON(`/api/orders/${encodeURIComponent(id)}/refresh`)

/** Batas persil (GeoJSON) untuk satu petak bbox [minx, miny, maxx, maxy]. */
export async function getParcels(bbox, signal) {
  const res = await fetch(`${BASE}/api/parcels?bbox=${bbox.map((v) => v.toFixed(6)).join(',')}`, { signal })
  if (!res.ok) return handle(res)
  return res.json() // application/geo+json
}

/** Geocoding gratis via Nominatim (OpenStreetMap). Maks 1 permintaan/detik. */
export async function searchPlace(q) {
  const url = `https://nominatim.openstreetmap.org/search?format=jsonv2&limit=6&countrycodes=id&accept-language=id&q=${encodeURIComponent(q)}`
  const res = await fetch(url, { headers: { Accept: 'application/json' } })
  if (!res.ok) throw new Error('Pencarian lokasi gagal')
  return res.json()
}
