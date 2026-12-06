<script setup>
// Konverter file KML/KMZ/GeoJSON -> Shapefile .zip (mirip atlas.co/convert/kml-to-shapefile).
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import * as api from '../lib/api.js'
import { downloadBlob, safeName } from '../lib/export.js'
import { addFeature, store, focusAll } from '../lib/store.js'
import { fmt } from '../lib/geo.js'
import { handleGateError, refreshMe } from '../lib/account.js'

const router = useRouter()
const file = ref(null)
const crs = ref('3857')
const drag = ref(false)
const busy = ref(false)
const err = ref('')
const preview = ref(null)
const done = ref('')

async function choose(f) {
  if (!f) return
  file.value = f
  err.value = ''
  done.value = ''
  preview.value = null
  busy.value = true
  try {
    preview.value = await api.importFile(f)
  } catch (e) {
    err.value = e.message
  } finally {
    busy.value = false
  }
}

function onDrop(e) {
  drag.value = false
  choose(e.dataTransfer.files?.[0])
}

async function convert() {
  busy.value = true
  err.value = ''
  try {
    const name = safeName(file.value.name.replace(/\.[^.]+$/, ''))
    const { blob, filename } = await api.convertFile(file.value, { crs: crs.value, name })
    downloadBlob(blob, filename)
    done.value = filename
    refreshMe().catch(() => {})
  } catch (e) {
    // Konverter juga mengikuti batas paket (gratis: 1x/hari, luas < 100 m²).
    if (!handleGateError(e, convert)) err.value = e.message
  } finally {
    busy.value = false
  }
}

function openInEditor() {
  for (const f of preview.value.geojson.features) {
    addFeature({ geometry: f.geometry, name: f.properties?.name, description: f.properties?.description }, { redraw: false })
  }
  store.rev++
  router.push('/digitasi').then(() => setTimeout(focusAll, 300))
}
</script>

<template>
  <div class="page">
    <h1>Konverter KML / KMZ / GeoJSON → Shapefile</h1>
    <p class="lead">
      Ubah poligon dari Google Earth, Google My Maps, atau aplikasi GPS menjadi Shapefile (.zip) sistem koordinat
      WGS 84 / Mercator Auxiliary Sphere yang siap diunggah ke OSS RBA. Data diproses di server kami dan tidak disimpan.
    </p>

    <label
      class="drop card"
      :class="{ drag }"
      @dragover.prevent="drag = true"
      @dragleave="drag = false"
      @drop.prevent="onDrop"
    >
      <input type="file" accept=".kml,.kmz,.geojson,.json,.zip" hidden @change="choose($event.target.files?.[0]); $event.target.value = ''" />
      <div class="icon">⇪</div>
      <b>{{ file ? file.name : 'Tarik & lepas file di sini, atau klik untuk memilih' }}</b>
      <span class="hint">.kml · .kmz · .geojson · .json · .zip (shapefile) — maks 20 MB</span>
    </label>

    <div v-if="busy" class="alert alert--info" style="margin-top: 16px">Memproses…</div>
    <div v-if="err" class="alert alert--err" style="margin-top: 16px">{{ err }}</div>

    <div v-if="preview" class="card result">
      <div class="row">
        <h3 style="margin: 0">{{ preview.geojson.features.length }} poligon ditemukan</h3>
        <span class="badge" :class="preview.report.valid ? 'badge--ok' : 'badge--err'" style="margin-left: auto">
          {{ preview.report.valid ? '✓ Valid' : `✕ ${preview.report.errors.length} kesalahan` }}
        </span>
      </div>
      <table class="tbl">
        <thead><tr><th>#</th><th>Nama</th><th>Titik</th><th>Luas</th></tr></thead>
        <tbody>
          <tr v-for="s in preview.report.features" :key="s.index">
            <td>{{ s.index + 1 }}</td>
            <td>{{ s.name || '—' }}</td>
            <td>{{ s.vertices }}</td>
            <td>{{ fmt.area(s.area_m2) }} <small>({{ fmt.num(s.area_ha, 4) }} ha)</small></td>
          </tr>
        </tbody>
      </table>
      <ul class="issues">
        <li v-for="(w, i) in preview.warnings" :key="'iw' + i" class="warn">{{ w }}</li>
        <li v-for="(e, i) in preview.report.errors" :key="'e' + i" class="err">{{ e.message }}</li>
        <li v-for="(w, i) in preview.report.warnings" :key="'w' + i" class="warn">{{ w.message }}</li>
      </ul>

      <label class="label">Sistem koordinat output</label>
      <select v-model="crs" class="input" style="max-width: 460px">
        <option value="3857">WGS 84 / Mercator Auxiliary Sphere (EPSG:3857) — OSS RBA</option>
        <option value="4326">WGS 84 Geografis (EPSG:4326)</option>
      </select>
      <div class="row" style="margin-top: 14px; flex-wrap: wrap">
        <button class="btn btn--accent btn--lg" :disabled="busy || !preview.report.valid" @click="convert">⬇ Unduh Shapefile (.zip)</button>
        <button class="btn btn--lg" @click="openInEditor">✎ Buka &amp; edit di peta</button>
      </div>
      <p v-if="!preview.report.valid" class="hint">Perbaiki kesalahan terlebih dahulu — buka di peta untuk mengedit titik.</p>
      <div v-if="done" class="alert alert--ok" style="margin-top: 12px">Berhasil! <b>{{ done }}</b> telah diunduh.</div>
    </div>
  </div>
</template>

<style scoped>
.lead { color: var(--ink-2); max-width: 760px; }
.drop { margin-top: 24px; display: flex; flex-direction: column; align-items: center; gap: 6px; padding: 48px 20px; border: 2px dashed #b9c7c4; cursor: pointer; text-align: center; transition: 0.15s; }
.drop:hover, .drop.drag { border-color: var(--brand-2); background: var(--brand-soft); }
.icon { font-size: 34px; color: var(--brand-2); }
.result { margin-top: 20px; padding: 20px; }
.tbl { width: 100%; border-collapse: collapse; margin-top: 12px; font-size: 14px; }
.tbl th, .tbl td { text-align: left; padding: 6px 8px; border-bottom: 1px solid var(--line); }
.tbl th { color: var(--ink-2); font-weight: 600; font-size: 13px; }
.issues { list-style: none; padding: 0; margin: 10px 0; font-size: 13.5px; }
.issues li { padding: 6px 10px; border-radius: 6px; margin-top: 4px; }
.issues .err { background: var(--danger-soft); color: #7d241b; }
.issues .warn { background: var(--warn-soft); color: #6b4800; }
</style>
