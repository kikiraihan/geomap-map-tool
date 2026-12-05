<script setup>
// Panel atribut + statistik + tabel koordinat untuk poligon terpilih.
import { computed, ref, watch } from 'vue'
import { store, updateGeometry, removeFeature, focusFeature, focusPoint } from '../lib/store.js'
import { areaM2, perimeterM, vertexCount, outerRingLatLng, replaceOuterRing, isComplex, hasKinks, fmt } from '../lib/geo.js'
import { toDMS, parseCoordValue } from '../lib/coords.js'
import CoordinateDialog from './CoordinateDialog.vue'

const props = defineProps({ feature: { type: Object, required: true }, editing: Boolean })
const emit = defineEmits(['toggle-edit'])

const showDms = ref(false)
const dialog = ref(false)
const rows = ref([])
const rowErr = ref('')

const stats = computed(() => {
  const g = props.feature.geometry
  return { area: areaM2(g), per: perimeterM(g), n: vertexCount(g), complex: isComplex(g), kink: hasKinks(g) }
})

watch(
  () => props.feature.geometry,
  (g) => {
    rows.value = outerRingLatLng(g).map(([lat, lng]) => ({ lat: String(+lat.toFixed(8)), lng: String(+lng.toFixed(8)) }))
    rowErr.value = ''
  },
  { immediate: true, deep: true },
)

function commit() {
  const pts = []
  for (const [i, r] of rows.value.entries()) {
    const a = parseCoordValue(r.lat)
    const b = parseCoordValue(r.lng)
    if (!a || !b || Math.abs(a.value) > 90 || Math.abs(b.value) > 180) {
      rowErr.value = `Titik ${i + 1} tidak valid.`
      return
    }
    pts.push([a.value, b.value])
  }
  if (pts.length < 3) {
    rowErr.value = 'Minimal 3 titik.'
    return
  }
  rowErr.value = ''
  updateGeometry(props.feature.id, replaceOuterRing(props.feature.geometry, pts))
}

function insertAfter(i) {
  const a = rows.value[i]
  const b = rows.value[(i + 1) % rows.value.length]
  const mid = (x, y) => String(+((Number(x) + Number(y)) / 2).toFixed(8))
  rows.value.splice(i + 1, 0, { lat: mid(a.lat, b.lat), lng: mid(a.lng, b.lng) })
  commit()
}

function removeRow(i) {
  if (rows.value.length <= 3) {
    rowErr.value = 'Poligon minimal 3 titik.'
    return
  }
  rows.value.splice(i, 1)
  commit()
}

function reverseOrder() {
  rows.value.reverse()
  commit()
}

function copyCoords() {
  const t = rows.value.map((r, i) => `${i + 1}\t${r.lat}\t${r.lng}`).join('\n')
  navigator.clipboard?.writeText(`No\tLintang\tBujur\n${t}`)
}

function replaceAll(points) {
  updateGeometry(props.feature.id, replaceOuterRing(props.feature.geometry, points))
  dialog.value = false
  focusFeature(props.feature.id)
}

function remove() {
  if (confirm(`Hapus "${props.feature.name}"?`)) removeFeature(props.feature.id)
}

const dialogText = computed(() => rows.value.map((r) => `${r.lat}, ${r.lng}`).join('\n'))
</script>

<template>
  <div class="editor">
    <label class="label">Nama lokasi / usaha</label>
    <input v-model="feature.name" class="input" maxlength="100" placeholder="mis. Toko Maju Jaya" />
    <label class="label">Keterangan (opsional)</label>
    <input v-model="feature.description" class="input" maxlength="254" placeholder="mis. Alamat / NIB / KBLI" />

    <div class="stats">
      <div><span>Luas</span><b>{{ fmt.area(stats.area) }}</b><small>{{ fmt.ha(stats.area) }}</small></div>
      <div><span>Keliling</span><b>{{ fmt.len(stats.per) }}</b></div>
      <div><span>Titik</span><b>{{ stats.n }}</b></div>
    </div>
    <div v-if="stats.kink" class="alert alert--err" style="margin-bottom: 8px">Garis batas berpotongan (self-intersection).</div>

    <div class="row wrap">
      <button class="btn btn--sm" :class="{ active: editing }" @click="emit('toggle-edit')">
        {{ editing ? '✓ Selesai edit' : '✎ Edit titik di peta' }}
      </button>
      <button class="btn btn--sm" @click="focusFeature(feature.id)">⌖ Zoom</button>
      <button class="btn btn--sm" @click="dialog = true">⌨ Ganti koordinat</button>
      <button class="btn btn--sm btn--danger" @click="remove">🗑 Hapus</button>
    </div>

    <div class="table-head">
      <b>Koordinat batas luar</b>
      <label class="hint" style="margin: 0 0 0 auto"><input v-model="showDms" type="checkbox" /> DMS</label>
      <button class="btn btn--ghost btn--sm" title="Salin ke clipboard (bisa paste ke Excel)" @click="copyCoords">Salin</button>
      <button class="btn btn--ghost btn--sm" title="Balik urutan titik" @click="reverseOrder">⇅</button>
    </div>
    <p v-if="stats.complex" class="hint">Poligon memiliki lubang/beberapa bagian; tabel hanya menampilkan batas luar bagian pertama.</p>
    <div class="coord-table">
      <table>
        <thead>
          <tr><th>#</th><th>Lintang (Y)</th><th>Bujur (X)</th><th></th></tr>
        </thead>
        <tbody>
          <tr v-for="(r, i) in rows" :key="i">
            <td class="n"><a href="#" @click.prevent="focusPoint(+r.lat, +r.lng, 19, `Titik ${i + 1}`)">{{ i + 1 }}</a></td>
            <template v-if="showDms">
              <td class="mono dms">{{ toDMS(+r.lat, true) }}</td>
              <td class="mono dms">{{ toDMS(+r.lng, false) }}</td>
            </template>
            <template v-else>
              <td><input v-model="r.lat" class="cell mono" @change="commit" /></td>
              <td><input v-model="r.lng" class="cell mono" @change="commit" /></td>
            </template>
            <td class="act">
              <button title="Sisipkan titik setelah ini" @click="insertAfter(i)">＋</button>
              <button title="Hapus titik" @click="removeRow(i)">−</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="rowErr" class="alert alert--err" style="margin-top: 6px">{{ rowErr }}</div>

    <CoordinateDialog
      v-if="dialog"
      title="Ganti Koordinat Poligon"
      submit-label="Terapkan"
      :initial="dialogText"
      @apply="replaceAll"
      @close="dialog = false"
    />
  </div>
</template>

<style scoped>
.stats { display: grid; grid-template-columns: 1.4fr 1fr 0.6fr; gap: 6px; margin: 12px 0 8px; }
.stats div { background: var(--brand-soft); border-radius: 8px; padding: 6px 8px; display: flex; flex-direction: column; }
.stats span { font-size: 11px; color: var(--ink-3); text-transform: uppercase; letter-spacing: 0.4px; }
.stats b { font-size: 14px; color: var(--brand); }
.stats small { font-size: 11.5px; color: var(--ink-2); }
.wrap { flex-wrap: wrap; gap: 6px; }
.table-head { display: flex; align-items: center; gap: 4px; margin: 14px 0 4px; font-size: 13px; }
.coord-table { max-height: 260px; overflow: auto; border: 1px solid var(--line); border-radius: 8px; }
table { width: 100%; border-collapse: collapse; font-size: 12.5px; }
th { position: sticky; top: 0; background: #f2f5f4; text-align: left; font-weight: 600; color: var(--ink-2); padding: 5px 6px; z-index: 1; }
td { border-top: 1px solid var(--line); padding: 2px 4px; }
td.n { width: 28px; text-align: center; color: var(--ink-3); }
td.n a { color: var(--brand-2); text-decoration: none; font-weight: 600; }
td.dms { padding: 6px; }
.cell { width: 100%; border: 1px solid transparent; background: transparent; padding: 4px; border-radius: 4px; font-size: 12.5px; }
.cell:focus { border-color: var(--brand-2); background: #fff; outline: none; }
td.act { width: 52px; white-space: nowrap; }
td.act button { border: 0; background: none; cursor: pointer; color: var(--ink-3); font-size: 15px; padding: 0 4px; }
td.act button:hover { color: var(--brand); }
</style>
