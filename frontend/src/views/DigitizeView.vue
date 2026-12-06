<script setup>
// Halaman utama tool: cari lokasi -> buat poligon -> isi atribut -> validasi -> unduh SHP.
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import MapView from '../components/MapView.vue'
import CoordinateDialog from '../components/CoordinateDialog.vue'
import FeatureEditor from '../components/FeatureEditor.vue'
import { store, addFeature, clearAll, focusAll, focusFeature, focusPoint, selected } from '../lib/store.js'
import { polygonFromLatLngs, areaM2, fmt } from '../lib/geo.js'
import { parseSinglePoint } from '../lib/coords.js'
import { toFeatureCollection, downloadBlob, safeName } from '../lib/export.js'
import * as api from '../lib/api.js'
import { account, handleGateError, openPricing, openAuth, refreshMe, showDisclaimerOnce } from '../lib/account.js'
import { reference, setImportedReference, clearImportedReference } from '../lib/reference.js'

const mapRef = ref(null)
const query = ref('')
const results = ref([])
const searching = ref(false)
const searchErr = ref('')
const coordDialog = ref(false)
const importing = ref(false)
const importMsg = ref(null)
const crs = ref('3857')
const fileName = ref('')
const report = ref(null)
const reportStale = ref(false)
const busy = ref(false)
const exportErr = ref('')
const editing = ref(false)
const panelOpen = ref(true)
const refImporting = ref(false)
const refMsg = ref(null)

onMounted(showDisclaimerOnce)

const sel = computed(() => selected())
const totalArea = computed(() => store.features.reduce((s, f) => s + areaM2(f.geometry), 0))
// Paket gratis: luas total harus < batas (dicek ulang di server).
const freeUser = computed(() => account.loaded && account.accounts && !account.plan.premium)
const overFreeArea = computed(() => freeUser.value && store.features.length > 0 && totalArea.value >= account.free.max_area_m2)

watch(
  () => store.features.map((f) => [f.geometry, f.name]),
  () => {
    if (report.value) reportStale.value = true
    exportErr.value = ''
  },
  { deep: true },
)
watch(
  () => store.selectedId,
  () => (editing.value = mapRef.value?.isEditing(store.selectedId) || false),
)

// ---------- 1. cari lokasi ----------
async function search() {
  searchErr.value = ''
  results.value = []
  const q = query.value.trim()
  if (!q) return
  const pt = parseSinglePoint(q)
  if (pt) {
    focusPoint(pt[0], pt[1], 18, `${pt[0].toFixed(6)}, ${pt[1].toFixed(6)}`)
    return
  }
  searching.value = true
  try {
    results.value = await api.searchPlace(q)
    if (!results.value.length) searchErr.value = 'Lokasi tidak ditemukan. Coba kata kunci lain atau masukkan koordinat.'
  } catch (e) {
    searchErr.value = e.message
  } finally {
    searching.value = false
  }
}

function pick(r) {
  focusPoint(+r.lat, +r.lon, r.type === 'administrative' ? 13 : 18, r.display_name)
  results.value = []
}

// ---------- 2. buat poligon ----------
function draw(shape) {
  mapRef.value?.startDraw(shape)
}

function createFromCoords(points) {
  const id = addFeature({ geometry: polygonFromLatLngs(points) })
  coordDialog.value = false
  nextTick(() => focusFeature(id))
}

async function onImport(e) {
  const file = e.target.files?.[0]
  e.target.value = ''
  if (!file) return
  importing.value = true
  importMsg.value = null
  try {
    const res = await api.importFile(file)
    const ids = res.geojson.features.map((f) =>
      addFeature({ geometry: f.geometry, name: f.properties?.name, description: f.properties?.description }, { redraw: false }),
    )
    store.rev++
    const warn = [...res.warnings]
    importMsg.value = { type: 'ok', text: `${ids.length} poligon diimpor dari ${res.source}.`, warn }
    nextTick(() => focusAll())
  } catch (err) {
    importMsg.value = { type: 'err', text: err.message, warn: [] }
  } finally {
    importing.value = false
  }
}

// Peta referensi untuk magnet: poligon di file ini tidak ikut diunduh, hanya jadi target snapping.
async function onImportReference(e) {
  const file = e.target.files?.[0]
  e.target.value = ''
  if (!file) return
  refImporting.value = true
  refMsg.value = null
  try {
    const res = await api.importFile(file)
    setImportedReference(res.geojson, res.source)
    reference.magnet = true
    refMsg.value = { type: 'ok', text: `${res.geojson.features.length} poligon referensi dari ${res.source} siap jadi magnet.` }
  } catch (err) {
    refMsg.value = { type: 'err', text: err.message }
  } finally {
    refImporting.value = false
  }
}

function toggleEdit() {
  editing.value = mapRef.value?.toggleEdit(store.selectedId) || false
}

function resetAll() {
  if (confirm('Hapus semua poligon?')) {
    clearAll()
    report.value = null
  }
}

// ---------- 4. validasi & unduh ----------
const fc = () => toFeatureCollection(store.features)
const baseName = computed(() => safeName(fileName.value || sel.value?.name || store.features[0]?.name))

async function runValidate() {
  busy.value = true
  exportErr.value = ''
  try {
    report.value = await api.validate(fc())
    reportStale.value = false
  } catch (e) {
    exportErr.value = e.message
  } finally {
    busy.value = false
  }
}

async function downloadShp() {
  return download('shp')
}

// Semua format diunduh lewat server supaya batas paket (gratis / Akses Penuh) berlaku sama.
async function download(format) {
  if (!store.features.length) return
  busy.value = true
  exportErr.value = ''
  try {
    const { blob, filename } = await api.exportFile(fc(), { format, crs: crs.value, name: baseName.value })
    downloadBlob(blob, filename)
    if (format === 'shp') {
      report.value = await api.validate(fc())
      reportStale.value = false
    }
    refreshMe().catch(() => {})
  } catch (e) {
    if (handleGateError(e, () => download(format))) return
    exportErr.value = e.message
    if (e.report) {
      report.value = e.report
      reportStale.value = false
    }
  } finally {
    busy.value = false
  }
}

function downloadOther(kind) {
  return download(kind)
}

function gotoIssue(i) {
  const f = store.features[i.feature]
  if (i.point) focusPoint(i.point[1], i.point[0], 19, i.message)
  else if (f) focusFeature(f.id)
  if (f) store.selectedId = f.id
}
</script>

<template>
  <div class="digitize" :class="{ collapsed: !panelOpen }">
    <aside class="panel">
      <section>
        <h4><span class="step">1</span> Cari lokasi</h4>
        <form class="row" @submit.prevent="search">
          <input v-model="query" class="input grow" placeholder="Nama tempat / alamat, atau -6.1754, 106.8272" />
          <button class="btn btn--primary" :disabled="searching">{{ searching ? '…' : 'Cari' }}</button>
        </form>
        <ul v-if="results.length" class="results">
          <li v-for="r in results" :key="r.place_id" @click="pick(r)">{{ r.display_name }}</li>
        </ul>
        <p v-if="searchErr" class="hint" style="color: var(--danger)">{{ searchErr }}</p>
        <button class="btn btn--sm btn--ghost" style="margin-top: 4px" @click="mapRef?.locate()">◎ Gunakan lokasi saya (GPS)</button>
      </section>

      <section>
        <h4><span class="step">2</span> Buat poligon</h4>
        <div class="grid2">
          <button class="btn" @click="draw('Polygon')">⬠ Gambar poligon</button>
          <button class="btn" @click="draw('Rectangle')">▭ Gambar persegi</button>
          <button class="btn" @click="coordDialog = true">⌨ Input koordinat</button>
          <label class="btn" :class="{ disabled: importing }">
            {{ importing ? 'Mengimpor…' : '⇪ Impor file' }}
            <input type="file" accept=".kml,.kmz,.geojson,.json,.zip" hidden @change="onImport" />
          </label>
        </div>
        <p class="hint">
          Klik titik-titik sudut lokasi di peta, klik titik pertama untuk menutup. Impor mendukung KML, KMZ, GeoJSON, dan SHP (.zip).
        </p>
        <p class="hint">
          🧲 <b>Magnet</b>: titik yang Anda klik menempel otomatis ke sudut/garis batas persil &amp; peta referensi.
          Tahan <kbd>Alt</kbd> atau geser kursor menjauh untuk melepas.
        </p>
        <div class="row" style="margin-top: 6px; flex-wrap: wrap">
          <label class="btn btn--sm" :class="{ disabled: refImporting }" title="Poligon dari file ini hanya jadi target magnet, tidak ikut diunduh">
            {{ refImporting ? 'Mengimpor…' : '🧲 Impor peta referensi' }}
            <input type="file" accept=".kml,.kmz,.geojson,.json,.zip" hidden @change="onImportReference" />
          </label>
          <span v-if="reference.importedName" class="hint" style="margin: 0">{{ reference.importedName }}</span>
          <button v-if="reference.importedName" class="btn btn--sm btn--ghost" @click="clearImportedReference(); refMsg = null">Hapus</button>
        </div>
        <div v-if="refMsg" class="alert" :class="refMsg.type === 'ok' ? 'alert--ok' : 'alert--err'" style="margin-top: 6px">{{ refMsg.text }}</div>
        <div v-if="importMsg" class="alert" :class="importMsg.type === 'ok' ? 'alert--ok' : 'alert--err'" style="margin-top: 6px">
          {{ importMsg.text }}
          <div v-for="w in importMsg.warn" :key="w" class="hint">⚠ {{ w }}</div>
        </div>
      </section>

      <section>
        <h4>
          <span class="step">3</span> Poligon &amp; atribut
          <span v-if="store.features.length" class="badge badge--ok" style="margin-left: auto">{{ fmt.ha(totalArea) }}</span>
        </h4>
        <p v-if="!store.features.length" class="empty">Belum ada poligon. Gambar di peta, input koordinat, atau impor file.</p>
        <ul v-else class="flist">
          <li v-for="(f, i) in store.features" :key="f.id" :class="{ on: f.id === store.selectedId }" @click="store.selectedId = f.id">
            <span class="idx">{{ i + 1 }}</span>
            <span class="grow name">{{ f.name || 'Tanpa nama' }}</span>
            <small>{{ fmt.num(areaM2(f.geometry), 0) }} m²</small>
          </li>
        </ul>
        <FeatureEditor v-if="sel" :key="sel.id" :feature="sel" :editing="editing" @toggle-edit="toggleEdit" />
        <button v-if="store.features.length > 1" class="btn btn--sm btn--ghost" style="margin-top: 8px" @click="resetAll">Hapus semua</button>
      </section>

      <section>
        <h4><span class="step">4</span> Validasi &amp; unduh</h4>
        <div v-if="account.loaded && account.accounts" class="plan-box" :class="{ premium: account.plan.premium }">
          <template v-if="account.plan.premium">
            <b>Akses Penuh aktif</b> — download sepuasnya, luas tanpa batas.
          </template>
          <template v-else>
            <b>Paket Gratis</b>:
            <template v-if="account.user">sisa {{ account.usage?.downloads_left ?? account.free.daily_downloads }}x download hari ini</template>
            <template v-else>{{ account.free.daily_downloads }}x download/hari (perlu <a href="#" @click.prevent="openAuth('register')">akun gratis</a>)</template>
            · luas &lt; {{ account.free.max_area_m2 }} m².
            <a href="#" @click.prevent="openPricing()">Buka Akses Penuh</a>
          </template>
        </div>
        <div v-if="overFreeArea" class="alert alert--warn" style="margin-bottom: 8px">
          Luas {{ fmt.area(totalArea) }} melebihi batas paket Gratis (&lt; {{ account.free.max_area_m2 }} m²).
          <a href="#" @click.prevent="openPricing()">Buka Akses Penuh</a> untuk mengunduh tanpa batas luas.
        </div>
        <label class="label">Sistem koordinat output</label>
        <select v-model="crs" class="input">
          <option value="3857">WGS 84 / Mercator Auxiliary Sphere (EPSG:3857) — OSS RBA</option>
          <option value="4326">WGS 84 Geografis (EPSG:4326)</option>
        </select>
        <label class="label">Nama file</label>
        <div class="row">
          <input v-model="fileName" class="input grow" :placeholder="baseName" />
          <span class="hint" style="margin: 0">.zip</span>
        </div>
        <div class="row" style="margin-top: 12px">
          <button class="btn" :disabled="busy || !store.features.length" @click="runValidate">✓ Validasi</button>
          <button class="btn btn--accent grow" :disabled="busy || !store.features.length" @click="downloadShp">
            ⬇ Unduh Shapefile (.zip)
          </button>
        </div>
        <div v-if="exportErr" class="alert alert--err" style="margin-top: 8px">{{ exportErr }}</div>

        <div v-if="report" class="report" :class="{ stale: reportStale }">
          <div class="row">
            <span class="badge" :class="report.valid ? 'badge--ok' : 'badge--err'">
              {{ report.valid ? '✓ Lolos validasi' : `✕ ${report.errors.length} kesalahan` }}
            </span>
            <span v-if="report.warnings.length" class="badge badge--warn">{{ report.warnings.length }} peringatan</span>
            <span v-if="reportStale" class="hint" style="margin: 0 0 0 auto">data berubah — validasi ulang</span>
          </div>
          <ul>
            <li v-for="(e, i) in report.errors" :key="'e' + i" class="err" @click="gotoIssue(e)">{{ e.message }}</li>
            <li v-for="(w, i) in report.warnings" :key="'w' + i" class="warn" @click="gotoIssue(w)">{{ w.message }}</li>
          </ul>
          <p v-if="report.valid" class="hint">Total luas {{ fmt.area(report.total_area_m2) }} ({{ fmt.num(report.total_area_ha, 4) }} ha).</p>
        </div>

        <details class="more">
          <summary>Format lain</summary>
          <div class="row" style="margin-top: 6px">
            <button class="btn btn--sm" :disabled="busy || !store.features.length" @click="downloadOther('kml')">KML</button>
            <button class="btn btn--sm" :disabled="busy || !store.features.length" @click="downloadOther('geojson')">GeoJSON</button>
            <button class="btn btn--sm" :disabled="busy || !store.features.length" @click="downloadOther('csv')">CSV koordinat</button>
          </div>
        </details>
        <p class="hint">
          File .zip berisi <code>.shp .shx .dbf .prj .cpg</code> langsung di root, siap diunggah pada kolom
          <i>Unggah Polygon Posisi Lokasi</i> di OSS RBA. <RouterLink to="/panduan">Lihat panduan</RouterLink>.
        </p>
      </section>
    </aside>

    <button class="panel-toggle" :title="panelOpen ? 'Sembunyikan panel' : 'Tampilkan panel'" @click="panelOpen = !panelOpen; $nextTick(() => mapRef?.invalidate())">
      {{ panelOpen ? '‹' : '›' }}
    </button>

    <div class="map-area">
      <MapView ref="mapRef" />
    </div>

    <CoordinateDialog v-if="coordDialog" @apply="createFromCoords" @close="coordDialog = false" />
  </div>
</template>

<style scoped>
.digitize { flex: 1; min-height: 0; display: grid; grid-template-columns: 390px 1fr; position: relative; }
.digitize.collapsed { grid-template-columns: 0 1fr; }
.digitize.collapsed .panel { visibility: hidden; }
.panel { overflow-y: auto; background: #fff; border-right: 1px solid var(--line); }
.panel section { padding: 14px 16px; border-bottom: 1px solid var(--line); }
.panel h4 { display: flex; align-items: center; gap: 8px; font-size: 14.5px; margin-bottom: 10px; }
.step { width: 22px; height: 22px; border-radius: 50%; background: var(--brand); color: #fff; font-size: 12px; display: inline-flex; align-items: center; justify-content: center; flex: none; }
.grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 6px; }
.grid2 .btn { justify-content: flex-start; }
.btn.disabled { opacity: 0.6; pointer-events: none; }
.results { list-style: none; margin: 6px 0 0; padding: 0; border: 1px solid var(--line); border-radius: 8px; max-height: 220px; overflow: auto; }
.results li { padding: 7px 10px; font-size: 13px; cursor: pointer; border-top: 1px solid var(--line); }
.results li:first-child { border-top: 0; }
.results li:hover { background: var(--brand-soft); }
.empty { color: var(--ink-3); font-size: 13.5px; margin: 0; }
.flist { list-style: none; margin: 0 0 6px; padding: 0; }
.flist li { display: flex; align-items: center; gap: 8px; padding: 6px 8px; border-radius: 8px; cursor: pointer; font-size: 13.5px; }
.flist li:hover { background: #f4f7f6; }
.flist li.on { background: #fff1e8; outline: 1px solid #ffc6a5; }
.flist .idx { width: 20px; height: 20px; border-radius: 5px; background: var(--accent); color: #3a2600; font-size: 11px; font-weight: 700; display: inline-flex; align-items: center; justify-content: center; }
.flist .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.flist small { color: var(--ink-3); }
.report { margin-top: 10px; border: 1px solid var(--line); border-radius: 8px; padding: 8px 10px; }
.report.stale { opacity: 0.6; }
.report ul { margin: 6px 0 0; padding: 0; list-style: none; font-size: 13px; }
.report li { padding: 5px 8px; border-radius: 6px; margin-top: 4px; cursor: pointer; }
.report li.err { background: var(--danger-soft); color: #7d241b; }
.report li.warn { background: var(--warn-soft); color: #6b4800; }
.more { margin-top: 10px; font-size: 13.5px; }
.plan-box { font-size: 13px; background: var(--warn-soft); color: #6b4800; border-radius: 8px; padding: 8px 10px; margin-bottom: 8px; }
.plan-box.premium { background: var(--ok-soft); color: #14583a; }
kbd { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 11px; border: 1px solid var(--line); border-bottom-width: 2px; border-radius: 4px; padding: 0 4px; background: #fff; }
.more summary { cursor: pointer; color: var(--ink-2); }
.map-area { position: relative; min-height: 0; }
.panel-toggle {
  position: absolute; top: 50%; left: 390px; z-index: 1000; transform: translateY(-50%);
  width: 18px; height: 56px; border: 1px solid var(--line); border-left: 0; background: #fff; border-radius: 0 8px 8px 0;
  cursor: pointer; color: var(--ink-2); padding: 0;
}
.collapsed .panel-toggle { left: 0; }

@media (max-width: 760px) {
  .digitize, .digitize.collapsed { display: flex; flex-direction: column; overflow-y: auto; }
  .map-area { height: 58vh; flex: none; order: -1; }
  .panel { overflow: visible; border-right: 0; }
  .digitize.collapsed .panel { visibility: visible; }
  .panel-toggle { display: none; }
}
</style>
