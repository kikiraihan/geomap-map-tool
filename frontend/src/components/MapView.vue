<script setup>
// Peta Leaflet + Geoman: menggambar, mengedit, memotong (lubang), dan menampilkan poligon dari store.
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import L from 'leaflet'
import 'leaflet/dist/leaflet.css'
import '@geoman-io/leaflet-geoman-free'
import '@geoman-io/leaflet-geoman-free/dist/leaflet-geoman.css'
import { store, addFeature, updateGeometry, removeFeature } from '../lib/store.js'
import { createBasemaps, createConfigOverlays } from '../lib/basemaps.js'
import { toDMS } from '../lib/coords.js'
import { outerRingLatLng } from '../lib/geo.js'
import { reference, tilesFor } from '../lib/reference.js'
import { account, ui, showDisclaimerOnce } from '../lib/account.js'
import { getParcels } from '../lib/api.js'

const el = ref(null)
const mouse = ref(null)
let map, group, labels, marker, gpsCircle
const layers = new Map() // featureId -> L.Polygon

// ---- magnet (snapping ke lapisan referensi) ----
// Lapisan referensi: pmIgnore (tidak bisa diedit/dihapus/dipotong) tapi snapIgnore:false
// sehingga tetap menjadi target snapping Geoman. Sudut (vertex) diprioritaskan daripada garis.
const SNAP_PX = 18
const REF_STYLE = { color: '#ffb020', weight: 1.6, opacity: 0.95, fill: false, interactive: false, pmIgnore: true, snapIgnore: false }
let refGroup, parcelGroup, layerCtl, snapHint
const parcelTiles = new Map() // key petak -> L.GeoJSON
let parcelAbort = null

const STYLE = { color: '#f5b43c', weight: 3, fillColor: '#f5b43c', fillOpacity: 0.18 }
const STYLE_SEL = { color: '#ff5a1f', weight: 3.5, fillColor: '#ff5a1f', fillOpacity: 0.22 }

defineExpose({
  startDraw(shape = 'Polygon') {
    map.pm.enableDraw(shape, { snappable: reference.magnet, snapDistance: SNAP_PX })
  },
  locate() {
    map.locate({ setView: true, maxZoom: 18, enableHighAccuracy: true })
  },
  toggleEdit(id) {
    const l = layers.get(id)
    if (!l) return false
    if (l.pm.enabled()) l.pm.disable()
    else l.pm.enable({ allowSelfIntersection: false, snappable: reference.magnet, snapDistance: SNAP_PX })
    return l.pm.enabled()
  },
  isEditing(id) {
    return !!layers.get(id)?.pm.enabled()
  },
  invalidate() {
    map?.invalidateSize()
  },
})

function geometryToLatLngs(g) {
  return g.type === 'Polygon' ? L.GeoJSON.coordsToLatLngs(g.coordinates, 1) : L.GeoJSON.coordsToLatLngs(g.coordinates, 2)
}

function syncFromLayer(layer) {
  const id = layer.featureId
  if (id == null) return
  updateGeometry(id, layer.toGeoJSON(false).geometry, { redraw: false })
  drawLabels()
}

function render() {
  // simpan status edit agar tidak hilang saat redraw
  const editing = new Set([...layers].filter(([, l]) => l.pm.enabled()).map(([id]) => id))
  group.clearLayers()
  layers.clear()
  for (const f of store.features) {
    if (!f.geometry) continue
    const layer = L.polygon(geometryToLatLngs(f.geometry), f.id === store.selectedId ? STYLE_SEL : STYLE)
    layer.featureId = f.id
    layer.bindTooltip(() => store.features.find((x) => x.id === f.id)?.name || '', {
      sticky: true,
      className: 'feature-label',
      direction: 'top',
    })
    layer.on('click', (e) => {
      L.DomEvent.stopPropagation(e)
      store.selectedId = f.id
    })
    layer.on('pm:edit pm:dragend pm:rotateend', () => syncFromLayer(layer))
    layer.on('pm:markerdrag', () => drawLabels(layer))
    layer.on('pm:snap', showSnapHint)
    layer.on('pm:unsnap pm:markerdragend', hideSnapHint)
    group.addLayer(layer)
    layers.set(f.id, layer)
    if (editing.has(f.id)) layer.pm.enable({ allowSelfIntersection: false, snappable: reference.magnet, snapDistance: SNAP_PX })
  }
  drawLabels()
}

function restyle() {
  for (const [id, l] of layers) l.setStyle(id === store.selectedId ? STYLE_SEL : STYLE)
  layers.get(store.selectedId)?.bringToFront()
  drawLabels()
}

/** Nomor titik pada ring luar poligon terpilih (sama dengan nomor di tabel koordinat). */
function drawLabels(liveLayer) {
  labels.clearLayers()
  const layer = liveLayer || layers.get(store.selectedId)
  if (!layer) return
  const geom = layer.toGeoJSON(false).geometry
  const pts = outerRingLatLng(geom)
  if (pts.length > 200) return
  pts.forEach(([lat, lng], i) => {
    L.marker([lat, lng], {
      interactive: false,
      keyboard: false,
      pmIgnore: true,
      icon: L.divIcon({ className: 'vertex-label', html: `<span>${i + 1}</span>`, iconSize: [0, 0] }),
    }).addTo(labels)
  })
}

function handleFocus(fc) {
  if (!fc || !map) return
  if (fc.type === 'feature') {
    const l = layers.get(fc.id)
    if (l) map.fitBounds(l.getBounds(), { padding: [40, 40], maxZoom: 19 })
  } else if (fc.type === 'all') {
    if (group.getLayers().length) map.fitBounds(group.getBounds(), { padding: [40, 40], maxZoom: 19 })
  } else if (fc.type === 'point') {
    map.setView([fc.lat, fc.lng], fc.zoom || 17)
    if (marker) marker.remove()
    marker = L.circleMarker([fc.lat, fc.lng], {
      radius: 8,
      color: '#fff',
      weight: 3,
      fillColor: '#d93025',
      fillOpacity: 1,
      pmIgnore: true,
    }).addTo(map)
    if (fc.label) marker.bindPopup(fc.label).openPopup()
  }
}

// ---------- magnet ----------
function showSnapHint(e) {
  if (!e?.snapLatLng || !map) return
  const isRef = !!e.layerInteractedWith?.options?.isReference
  const seg = e.segment || []
  const atVertex = seg.some((p) => p && p.lat === e.snapLatLng.lat && p.lng === e.snapLatLng.lng) || !seg.length
  const what = `${atVertex ? 'sudut' : 'garis'} ${isRef ? 'persil' : 'poligon'}`
  if (!snapHint) snapHint = L.tooltip({ permanent: true, direction: 'right', offset: [14, 0], className: 'snap-hint', interactive: false })
  snapHint.setLatLng(e.snapLatLng).setContent(`Menempel ke ${what} – tahan Alt untuk lepas`)
  if (!map.hasLayer(snapHint)) snapHint.addTo(map)
}

function hideSnapHint() {
  snapHint?.remove()
}

function applyMagnet() {
  map.pm.setGlobalOptions({ snappable: reference.magnet, snapDistance: SNAP_PX })
  // Mode gambar yang sedang aktif memakai opsi saat dimulai → mulai ulang dengan opsi baru.
  const shape = map.pm.Draw.getActiveShape?.()
  if (shape && map.pm.globalDrawModeEnabled()) {
    map.pm.disableDraw()
    map.pm.enableDraw(shape, { snappable: reference.magnet, snapDistance: SNAP_PX })
  }
  for (const l of layers.values()) {
    if (l.pm.enabled()) {
      l.pm.disable()
      l.pm.enable({ allowSelfIntersection: false, snappable: reference.magnet, snapDistance: SNAP_PX })
    }
  }
  if (!reference.magnet) hideSnapHint()
}

function refLayer(geojson) {
  return L.geoJSON(geojson, {
    pmIgnore: true,
    snapIgnore: false,
    interactive: false,
    style: () => REF_STYLE,
    onEachFeature: (_, l) => {
      l.options.isReference = true
      l.options.pmIgnore = true
      l.options.snapIgnore = false
    },
  })
}

function drawImportedReference() {
  refGroup.clearLayers()
  if (reference.imported) refGroup.addLayer(refLayer(reference.imported))
}

const parcelCfg = () => account.config?.parcels

async function loadParcels() {
  const cfg = parcelCfg()
  if (!map || !cfg?.enabled || !reference.parcels) return
  if (map.getZoom() < cfg.min_zoom) {
    reference.status = `Perbesar peta (zoom ≥ ${cfg.min_zoom}) untuk menampilkan batas persil`
    return
  }
  const b = map.getBounds()
  const tiles = tilesFor([b.getWest(), b.getSouth(), b.getEast(), b.getNorth()], cfg.tile_deg || 0.01)
  if (!tiles) {
    reference.status = 'Perbesar peta untuk menampilkan batas persil'
    return
  }
  const todo = tiles.filter((t) => !parcelTiles.has(t.key))
  if (!todo.length) {
    reference.status = ''
    return
  }
  if (parcelTiles.size > 300) {
    parcelGroup.clearLayers()
    parcelTiles.clear()
  }
  parcelAbort?.abort()
  const ctl = (parcelAbort = new AbortController())
  reference.status = 'Memuat batas persil…'
  let failed = 0
  await Promise.all(
    todo.map(async (t) => {
      try {
        const fc = await getParcels(t.bbox, ctl.signal)
        if (ctl.signal.aborted || parcelTiles.has(t.key)) return
        const l = refLayer(fc)
        parcelTiles.set(t.key, l)
        parcelGroup.addLayer(l)
      } catch (e) {
        if (e.name !== 'AbortError') failed++
      }
    }),
  )
  if (!ctl.signal.aborted) reference.status = failed ? 'Sebagian batas persil gagal dimuat' : ''
}

function syncParcelLayer() {
  if (!map || !parcelGroup) return
  const on = reference.parcels && parcelCfg()?.enabled
  if (on && !map.hasLayer(parcelGroup)) parcelGroup.addTo(map)
  if (!on && map.hasLayer(parcelGroup)) map.removeLayer(parcelGroup)
  if (on) loadParcels()
  else reference.status = ''
}

function setupParcelControl() {
  const cfg = parcelCfg()
  if (!cfg?.enabled || !layerCtl || setupParcelControl.done) return
  setupParcelControl.done = true
  layerCtl.addOverlay(parcelGroup, `${cfg.name || 'Batas persil'} (magnet)`)
  syncParcelLayer()
}

// Pola Ruang / Peta Dasar Pertanahan: URL diatur admin, datang lewat /api/config (async).
function setupConfigLayers() {
  if (!layerCtl || !account.config || setupConfigLayers.done) return
  setupConfigLayers.done = true
  for (const [name, layer] of Object.entries(createConfigOverlays(account.config.layers))) layerCtl.addOverlay(layer, name)
}

function toggleParcels() {
  reference.parcels = !reference.parcels
  if (reference.parcels) showDisclaimerOnce()
}

onMounted(() => {
  map = L.map(el.value, { center: [-2.5, 118], zoom: 5, maxZoom: 21, zoomControl: false })
  map.createPane('labels')
  map.getPane('labels').style.zIndex = 350
  map.getPane('labels').style.pointerEvents = 'none'

  const { base, overlays } = createBasemaps()
  base['Satelit (Esri)'].addTo(map)
  overlays['Label & batas wilayah'].addTo(map)
  L.control.zoom({ position: 'topright' }).addTo(map)
  layerCtl = L.control.layers(base, overlays, { position: 'topright', collapsed: true }).addTo(map)
  L.control.scale({ imperial: false, position: 'bottomright' }).addTo(map)

  group = L.featureGroup().addTo(map)
  labels = L.layerGroup().addTo(map)
  refGroup = L.featureGroup([], { pmIgnore: true }).addTo(map)
  parcelGroup = L.featureGroup([], { pmIgnore: true })
  drawImportedReference()

  map.pm.setLang('id')
  map.pm.setGlobalOptions({ allowSelfIntersection: false, snappable: reference.magnet, snapDistance: SNAP_PX })
  map.pm.addControls({
    position: 'topleft',
    drawMarker: false,
    drawCircleMarker: false,
    drawPolyline: false,
    drawCircle: false,
    drawText: false,
    drawPolygon: true,
    drawRectangle: true,
    editMode: true,
    dragMode: true,
    cutPolygon: true,
    removalMode: true,
    rotateMode: true,
  })

  map.on('pm:drawstart', ({ workingLayer }) => {
    workingLayer?.on('pm:snap', showSnapHint)
    workingLayer?.on('pm:unsnap', hideSnapHint)
  })
  map.on('pm:drawend', hideSnapHint)
  map.on('moveend', loadParcels)
  map.on('overlayadd', (e) => e.layer === parcelGroup && !reference.parcels && toggleParcels())
  map.on('overlayremove', (e) => e.layer === parcelGroup && reference.parcels && toggleParcels())
  setupParcelControl()
  setupConfigLayers()

  map.on('pm:create', (e) => {
    const geometry = e.layer.toGeoJSON(false).geometry
    map.removeLayer(e.layer)
    addFeature({ geometry })
  })
  map.on('pm:cut', (e) => {
    const id = e.originalLayer?.featureId
    const geometry = e.layer.toGeoJSON(false).geometry
    map.removeLayer(e.layer)
    if (id != null) updateGeometry(id, geometry)
  })
  map.on('pm:remove', (e) => {
    if (e.layer.featureId != null) removeFeature(e.layer.featureId)
  })
  map.on('mousemove', (e) => (mouse.value = e.latlng))
  map.on('mouseout', () => (mouse.value = null))
  map.on('locationfound', (e) => {
    gpsCircle?.remove()
    gpsCircle = L.circle(e.latlng, { radius: e.accuracy, color: '#1a73e8', weight: 1, fillOpacity: 0.12, pmIgnore: true }).addTo(map)
  })
  map.on('locationerror', () => alert('Lokasi tidak dapat diakses. Izinkan akses lokasi pada browser.'))

  render()
  if (store.features.length) handleFocus({ type: 'all' })
})

onBeforeUnmount(() => {
  parcelAbort?.abort()
  map?.remove()
})

watch(() => store.rev, render)
watch(() => store.selectedId, restyle)
watch(() => store.focus, handleFocus)
watch(() => reference.magnet, applyMagnet)
watch(() => reference.rev, drawImportedReference)
watch(() => reference.parcels, syncParcelLayer)
watch(() => account.config, setupParcelControl)
watch(() => account.config, setupConfigLayers)
// nama berubah -> label ikut (tooltip dinamis) ; geometri berubah dari tabel -> rev naik
</script>

<template>
  <div class="map-wrap">
    <div ref="el" class="map"></div>
    <div class="map-tools">
      <button
        class="tool"
        :class="{ on: reference.magnet }"
        :title="reference.magnet ? 'Magnet aktif: titik menempel ke sudut/garis persil & poligon. Tahan Alt untuk lepas.' : 'Magnet nonaktif'"
        @click="reference.magnet = !reference.magnet"
      >
        🧲 Magnet {{ reference.magnet ? 'aktif' : 'mati' }}
      </button>
      <button v-if="account.config?.parcels?.enabled" class="tool" :class="{ on: reference.parcels }" @click="toggleParcels">
        ▦ {{ account.config.parcels.name || 'Batas persil' }}
      </button>
      <button class="tool" title="Penafian (disclaimer) batas persil" @click="ui.disclaimer = true">ⓘ</button>
      <span v-if="reference.status" class="tool-status">{{ reference.status }}</span>
    </div>
    <div v-if="mouse" class="mouse-pos map-mouse">
      {{ mouse.lat.toFixed(7) }}, {{ mouse.lng.toFixed(7) }}
      <span class="dms">· {{ toDMS(mouse.lat, true) }}, {{ toDMS(mouse.lng, false) }}</span>
    </div>
  </div>
</template>

<style scoped>
.map-wrap { position: relative; width: 100%; height: 100%; }
.map { position: absolute; inset: 0; }
.map-mouse { position: absolute; left: 10px; bottom: 22px; z-index: 800; pointer-events: none; }
.dms { color: var(--ink-3); }
.map-tools { position: absolute; left: 10px; bottom: 50px; z-index: 800; display: flex; gap: 6px; flex-wrap: wrap; align-items: center; max-width: calc(100% - 20px); }
.tool { border: 0; background: rgb(255 255 255 / 95%); color: var(--ink-2); font: inherit; font-size: 12.5px; font-weight: 600; padding: 6px 10px; border-radius: 8px; box-shadow: 0 1px 4px rgb(0 0 0 / 25%); cursor: pointer; }
.tool.on { background: #fff4dc; color: #7a4d00; box-shadow: 0 0 0 2px #ffb020, 0 1px 4px rgb(0 0 0 / 25%); }
.tool-status { background: rgb(23 33 31 / 85%); color: #fff; font-size: 12px; padding: 5px 9px; border-radius: 8px; }
@media (max-width: 760px) { .dms { display: none; } }
</style>
