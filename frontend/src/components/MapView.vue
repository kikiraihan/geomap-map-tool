<script setup>
// Peta Leaflet + Geoman: menggambar, mengedit, memotong (lubang), dan menampilkan poligon dari store.
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import L from 'leaflet'
import 'leaflet/dist/leaflet.css'
import '@geoman-io/leaflet-geoman-free'
import '@geoman-io/leaflet-geoman-free/dist/leaflet-geoman.css'
import { store, addFeature, updateGeometry, removeFeature } from '../lib/store.js'
import { createBasemaps } from '../lib/basemaps.js'
import { toDMS } from '../lib/coords.js'
import { outerRingLatLng } from '../lib/geo.js'

const el = ref(null)
const mouse = ref(null)
let map, group, labels, marker, gpsCircle
const layers = new Map() // featureId -> L.Polygon

const STYLE = { color: '#f5b43c', weight: 3, fillColor: '#f5b43c', fillOpacity: 0.18 }
const STYLE_SEL = { color: '#ff5a1f', weight: 3.5, fillColor: '#ff5a1f', fillOpacity: 0.22 }

defineExpose({
  startDraw(shape = 'Polygon') {
    map.pm.enableDraw(shape, { snappable: true })
  },
  locate() {
    map.locate({ setView: true, maxZoom: 18, enableHighAccuracy: true })
  },
  toggleEdit(id) {
    const l = layers.get(id)
    if (!l) return false
    if (l.pm.enabled()) l.pm.disable()
    else l.pm.enable({ allowSelfIntersection: false, snappable: true })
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
    group.addLayer(layer)
    layers.set(f.id, layer)
    if (editing.has(f.id)) layer.pm.enable({ allowSelfIntersection: false, snappable: true })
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

onMounted(() => {
  map = L.map(el.value, { center: [-2.5, 118], zoom: 5, maxZoom: 21, zoomControl: false })
  map.createPane('labels')
  map.getPane('labels').style.zIndex = 350
  map.getPane('labels').style.pointerEvents = 'none'

  const { base, overlays } = createBasemaps()
  base['Satelit (Esri)'].addTo(map)
  overlays['Label & batas wilayah'].addTo(map)
  L.control.zoom({ position: 'topright' }).addTo(map)
  L.control.layers(base, overlays, { position: 'topright', collapsed: true }).addTo(map)
  L.control.scale({ imperial: false, position: 'bottomright' }).addTo(map)

  group = L.featureGroup().addTo(map)
  labels = L.layerGroup().addTo(map)

  map.pm.setLang('id')
  map.pm.setGlobalOptions({ allowSelfIntersection: false, snappable: true, snapDistance: 15 })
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

onBeforeUnmount(() => map?.remove())

watch(() => store.rev, render)
watch(() => store.selectedId, restyle)
watch(() => store.focus, handleFocus)
// nama berubah -> label ikut (tooltip dinamis) ; geometri berubah dari tabel -> rev naik
</script>

<template>
  <div class="map-wrap">
    <div ref="el" class="map"></div>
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
@media (max-width: 760px) { .dms { display: none; } }
</style>
