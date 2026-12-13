// Daftar peta dasar gratis. Google hanya diaktifkan bila VITE_ENABLE_GOOGLE_TILES=1
// (sekarang aktif bawaan; set VITE_ENABLE_GOOGLE_TILES=0 untuk mematikan)
// (akses tile Google tanpa API key/Map Tiles API tidak sesuai ToS Google — gunakan dengan risiko sendiri).
import L from 'leaflet'

const esri = 'https://server.arcgisonline.com/ArcGIS/rest/services'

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
  if (import.meta.env.VITE_ENABLE_GOOGLE_TILES !== '0') {
    // lyrs=m = peta jalan Google lengkap dengan nama jalan & titik tempat (POI); hl=id = label Bahasa Indonesia
    base['Google Maps'] = L.tileLayer('https://mt{s}.google.com/vt/lyrs=m&hl=id&x={x}&y={y}&z={z}', {
      ...common,
      maxNativeZoom: 20,
      subdomains: '0123',
      attribution: '&copy; Google',
    })
    base['Satelit (Google)'] = L.tileLayer('https://mt{s}.google.com/vt/lyrs=s&hl=id&x={x}&y={y}&z={z}', {
      ...common,
      maxNativeZoom: 20,
      subdomains: '0123',
      attribution: '&copy; Google',
    })
    base['Hybrid (Google)'] = L.tileLayer('https://mt{s}.google.com/vt/lyrs=y&hl=id&x={x}&y={y}&z={z}', {
      ...common,
      maxNativeZoom: 20,
      subdomains: '0123',
      attribution: '&copy; Google',
    })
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
  return { base, overlays }
}
