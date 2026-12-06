// State global sederhana (tanpa Pinia) untuk daftar poligon.
// Sumber kebenaran geometri = store. Peta menggambar ulang bila `rev` berubah
// (perubahan dari luar peta), sedangkan edit di peta langsung meng-update geometri.
import { reactive, watch } from 'vue'

const KEY = 'geomap-kkpr-v1'
let seq = 1

function load() {
  try {
    const raw = JSON.parse(localStorage.getItem(KEY) || 'null')
    if (raw && Array.isArray(raw.features)) {
      seq = raw.features.reduce((m, f) => Math.max(m, f.id), 0) + 1
      return raw.features
    }
  } catch {
    /* abaikan */
  }
  return []
}

export const store = reactive({
  features: load(), // { id, name, description, geometry }
  selectedId: null,
  rev: 0, // naik setiap ada perubahan yang perlu digambar ulang peta
  focus: null, // { type: 'feature'|'point'|'bounds', ... } permintaan zoom
})

watch(
  () => store.features,
  (v) => {
    try {
      localStorage.setItem(KEY, JSON.stringify({ features: v }))
    } catch {
      /* kuota penuh */
    }
  },
  { deep: true },
)

export function addFeature({ geometry, name, description }, { redraw = true, select = true } = {}) {
  const id = seq++
  store.features.push({
    id,
    name: name || `Lokasi ${id}`,
    description: description || '',
    geometry,
  })
  if (select) store.selectedId = id
  if (redraw) store.rev++
  return id
}

export function updateGeometry(id, geometry, { redraw = true } = {}) {
  const f = store.features.find((x) => x.id === id)
  if (!f) return
  f.geometry = geometry
  if (redraw) store.rev++
}

export function removeFeature(id, { redraw = true } = {}) {
  const i = store.features.findIndex((x) => x.id === id)
  if (i >= 0) store.features.splice(i, 1)
  if (store.selectedId === id) store.selectedId = store.features[0]?.id ?? null
  if (redraw) store.rev++
}

export function clearAll() {
  store.features.splice(0)
  store.selectedId = null
  store.rev++
}

export function selected() {
  return store.features.find((f) => f.id === store.selectedId) || null
}

export function focusFeature(id) {
  store.focus = { type: 'feature', id, t: Date.now() }
}

export function focusPoint(lat, lng, zoom = 17, label = '') {
  store.focus = { type: 'point', lat, lng, zoom, label, t: Date.now() }
}

export function focusAll() {
  store.focus = { type: 'all', t: Date.now() }
}
