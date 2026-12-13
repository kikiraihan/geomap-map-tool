// Daftar peta dasar gratis. Google hanya diaktifkan bila VITE_ENABLE_GOOGLE_TILES=1
// (sekarang aktif bawaan; set VITE_ENABLE_GOOGLE_TILES=0 untuk mematikan)
// (akses tile Google tanpa API key/Map Tiles API tidak sesuai ToS Google — gunakan dengan risiko sendiri).
import L from 'leaflet'

const esri = 'https://server.arcgisonline.com/ArcGIS/rest/services'
// Rupabumi Indonesia (RBI) — Badan Informasi Geospasial, layanan publik (cache XYZ EPSG:3857).
const rbi = 'https://geoservices.big.go.id/rbi/rest/services/BASEMAP/Rupabumi_Indonesia/MapServer'
// OpenFreeMap — peta vektor gratis tanpa API key (https://openfreemap.org).
const OPENFREEMAP_STYLE = 'https://tiles.openfreemap.org/styles/liberty'

// Layer Google (tile tidak resmi). lyrs: m = jalan + POI, s = satelit, p = terrain, y = hybrid.
const google = (lyrs) =>
  L.tileLayer(`https://mt{s}.google.com/vt/lyrs=${lyrs}&hl=id&x={x}&y={y}&z={z}`, {
    maxZoom: 21,
    maxNativeZoom: 20,
    subdomains: '0123',
    attribution: '&copy; Google',
  })

// Layer vektor OpenFreeMap. maplibre-gl (~1 MB) baru diunduh saat layer ini dipilih.
const LazyMaplibre = L.Layer.extend({
  initialize(options) {
    L.setOptions(this, options)
  },
  onAdd(map) {
    this._active = true
    if (this._gl) return void map.addLayer(this._gl)
    Promise.all([import('maplibre-gl'), import('@maplibre/maplibre-gl-leaflet'), import('maplibre-gl/dist/maplibre-gl.css')])
      .then(([, mod]) => {
        this._gl = mod.maplibreGL({ style: this.options.style, attributionControl: false, interactive: false })
        this._gl.getAttribution = () => this.options.attribution
        if (this._active && this._map) this._map.addLayer(this._gl)
      })
      .catch((e) => console.warn('OpenFreeMap gagal dimuat', e))
  },
  onRemove(map) {
    this._active = false
    if (this._gl) map.removeLayer(this._gl)
  },
  getAttribution() {
    return this.options.attribution
  },
})

export function createBasemaps() {
  const common = { maxZoom: 21 }
  const base = {
    'Satelit (Esri)': L.tileLayer(`${esri}/World_Imagery/MapServer/tile/{z}/{y}/{x}`, {
      ...common,
      maxNativeZoom: 19,
      attribution: 'Citra &copy; Esri, Maxar, Earthstar Geographics',
    }),
    'Jalan (OpenStreetMap)': L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png', {
      ...common,
      maxNativeZoom: 19,
      attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>',
    }),
    'Terang (Carto)': L.tileLayer('https://{s}.basemaps.cartocdn.com/rastertiles/voyager/{z}/{x}/{y}{r}.png', {
      ...common,
      maxNativeZoom: 20,
      subdomains: 'abcd',
      attribution: '&copy; OpenStreetMap &copy; CARTO',
    }),
    'Topografi (OpenTopoMap)': L.tileLayer('https://{s}.tile.opentopomap.org/{z}/{x}/{y}.png', {
      ...common,
      maxNativeZoom: 17,
      subdomains: 'abc',
      attribution: '&copy; OpenStreetMap, SRTM | &copy; OpenTopoMap (CC-BY-SA)',
    }),
  }
  const googleOn = import.meta.env.VITE_ENABLE_GOOGLE_TILES !== '0'
  // lyrs=m = peta jalan Google lengkap dengan nama jalan & titik tempat (POI); hl=id = label Bahasa Indonesia
  const googleLayers = googleOn
    ? {
        'Google Satellite': google('s'),
        'Google Street': google('m'),
        'Google Terrain': google('p'),
        'Google Hybrid': google('y'),
      }
    : {}
  // Urutan di kontrol layer: Google, Rupabumi Indonesia, Esri, OSM, OpenFreeMap, lalu sisanya.
  const { 'Satelit (Esri)': esriSat, 'Jalan (OpenStreetMap)': osm, ...others } = base
  const ordered = {
    ...googleLayers,
    'Rupabumi Indonesia (BIG)': L.tileLayer(`${rbi}/tile/{z}/{y}/{x}`, {
      ...common,
      maxNativeZoom: 18,
      attribution: 'Peta Rupabumi Indonesia &copy; <a href="https://www.big.go.id">Badan Informasi Geospasial</a>',
    }),
    'Satelit (Esri)': esriSat,
    'Jalan (OpenStreetMap)': osm,
    OpenFreeMap: new LazyMaplibre({
      style: OPENFREEMAP_STYLE,
      attribution: '<a href="https://openfreemap.org">OpenFreeMap</a> &copy; OpenStreetMap',
    }),
    ...others,
  }
  const overlays = {
    'Label & batas wilayah': L.tileLayer(`${esri}/Reference/World_Boundaries_and_Places/MapServer/tile/{z}/{y}/{x}`, {
      ...common,
      maxNativeZoom: 19,
      pane: 'labels',
    }),
    'Jalan (label)': L.tileLayer(`${esri}/Reference/World_Transportation/MapServer/tile/{z}/{y}/{x}`, {
      ...common,
      maxNativeZoom: 19,
      pane: 'labels',
    }),
  }
  return { base: ordered, overlays }
}

/**
 * Lapisan tematik yang URL-nya diatur dari dashboard admin (/api/config → layers):
 * Pola Ruang & Peta Dasar Pertanahan. Format URL yang diterima:
 *  - XYZ: memuat {z} {x} {y}, mis. https://…/MapServer/tile/{z}/{y}/{x}
 *  - WMS: URL GetMap/OWS berisi parameter layers=…, mis. https://…/geoserver/wms?layers=ws:pola_ruang
 */
export function createConfigOverlays(cfg = {}) {
  const defs = [
    ['Pola Ruang', cfg.pola_ruang, 0.6],
    ['Peta Dasar Pertanahan', cfg.peta_pertanahan, 0.8],
  ]
  const out = {}
  for (const [name, url, opacity] of defs) {
    const layer = url && layerFromUrl(url, { maxZoom: 21, opacity, attribution: name })
    if (layer) out[name] = layer
  }
  return out
}

export function layerFromUrl(url, opts = {}) {
  if (/\{z\}/.test(url) && /\{x\}/.test(url) && /\{y\}/.test(url)) return L.tileLayer(url, opts)
  let u
  try {
    u = new URL(url)
  } catch {
    return null
  }
  const q = {}
  for (const [k, v] of u.searchParams) q[k.toLowerCase()] = v
  if (!q.layers) return null
  u.search = ''
  return L.tileLayer.wms(u.toString(), {
    ...opts,
    layers: q.layers,
    styles: q.styles || '',
    format: q.format || 'image/png',
    transparent: true,
    version: q.version || '1.1.1',
  })
}
