<script setup>
import { computed, onMounted, ref } from 'vue'
import { adminApi, can, notify } from '../../lib/admin.js'
import { fmtDate } from '../../lib/account.js'

const d = ref(null)
const form = ref({})
const error = ref('')
const busy = ref(false)

// Definisi field: key → [label, tipe, keterangan]
const SECTIONS = [
  {
    title: 'Paket Gratis',
    fields: [
      ['free_daily_downloads', 'Download gratis per hari', 'number', 'Jumlah poligon berbeda per pengguna per hari (WIB). 0 = gratis tidak bisa mengunduh.'],
      ['free_max_area_m2', 'Luas maksimal gratis (m²)', 'number', 'Poligon dengan luas total ≥ nilai ini wajib Akses Penuh.'],
      ['free_daily_downloads_per_ip', 'Batas download gratis per IP', 'number', 'Mencegah satu perangkat membuat banyak akun gratis. 0 = tanpa batas IP.'],
    ],
  },
  {
    title: 'Pembayaran',
    fields: [['payments_enabled', 'Pembelian Akses Penuh dibuka', 'bool', 'Matikan sementara bila DOKU bermasalah / maintenance. Order yang sudah dibuat tetap diproses.']],
  },
  {
    title: 'Lapisan Persil (Magnet)',
    fields: [
      ['parcel_source_url', 'URL sumber (WFS / ArcGIS GeoJSON)', 'text', 'Wajib memuat {minx},{miny},{maxx},{maxy}. Kosongkan untuk mematikan. Pastikan Anda berhak memakai data tersebut.'],
      ['parcel_source_name', 'Nama sumber', 'text', 'Ditampilkan di peta, mis. "Data persil Pemkot X".'],
      ['parcel_source_link', 'Tautan sumber', 'text', 'Opsional, https://…'],
      ['parcel_min_zoom', 'Zoom minimal persil', 'number', '12–21. Persil hanya dimuat saat peta diperbesar sampai zoom ini.'],
    ],
  },
  {
    title: 'Lapisan Peta Tematik',
    fields: [
      ['pola_ruang_url', 'URL Pola Ruang', 'text', 'Tile XYZ berisi {z},{x},{y} atau URL WMS berisi layers=…. Kosong = tidak tampil. Pastikan Anda berhak memakai data tersebut.'],
      ['peta_pertanahan_url', 'URL Peta Dasar Pertanahan', 'text', 'Format sama dengan Pola Ruang. Muncul sebagai overlay di kontrol layer peta.'],
    ],
  },
  {
    title: 'Situs',
    fields: [
      ['announcement', 'Pengumuman (banner atas situs)', 'textarea', 'Kosong = tidak tampil. Maks 300 karakter, mis. info maintenance / promo.'],
      ['contact_email', 'Email kontak', 'text', 'Ditampilkan di halaman bantuan & pembayaran.'],
    ],
  },
]

function fill(r) {
  d.value = r
  form.value = JSON.parse(JSON.stringify(r.values))
}
async function load() {
  try {
    fill(await adminApi('GET', '/settings'))
  } catch (e) {
    error.value = e.message
  }
}
onMounted(load)

const changed = computed(() => {
  if (!d.value) return {}
  const out = {}
  for (const k of d.value.keys) if (JSON.stringify(form.value[k]) !== JSON.stringify(d.value.values[k])) out[k] = form.value[k]
  return out
})
const dirty = computed(() => Object.keys(changed.value).length > 0)
const meta = computed(() => Object.fromEntries((d.value?.meta || []).map((m) => [m.key, m])))

async function save(reset = []) {
  busy.value = true
  try {
    const values = { ...changed.value }
    for (const k of Object.keys(values)) if (typeof d.value.values[k] === 'number') values[k] = Number(values[k])
    fill(await adminApi('PUT', '/settings', { values: reset.length ? {} : values, reset }))
    notify(reset.length ? 'Dikembalikan ke nilai .env.' : 'Pengaturan disimpan & langsung berlaku.')
  } catch (e) {
    notify(e.message, 'err')
  } finally {
    busy.value = false
  }
}
const show = (v) => (typeof v === 'boolean' ? (v ? 'ya' : 'tidak') : v === '' ? '(kosong)' : v)
</script>

<template>
  <div v-if="error" class="alert alert--err">{{ error }}</div>
  <div v-else-if="!d" class="muted">Memuat…</div>
  <template v-else>
    <div v-if="!can('superadmin')" class="alert alert--info" style="margin-bottom: 12px">Hanya superadmin yang bisa mengubah pengaturan.</div>
    <p class="hint" style="margin-top: 0">
      Nilai di sini menimpa <code>.env</code> dan berlaku tanpa restart. Tombol "↺ .env" mengembalikan ke nilai bawaan server.
    </p>
    <div class="adm-grid2">
      <div v-for="sec in SECTIONS" :key="sec.title" class="card adm-panel">
        <h3>{{ sec.title }}</h3>
        <div v-for="[k, label, type, help] in sec.fields" :key="k" class="adm-field">
          <div class="row">
            <label class="label grow" :for="'s-' + k">
              {{ label }}
              <span v-if="d.overridden[k]" class="badge badge--blue" :title="meta[k] ? 'Diubah ' + fmtDate(meta[k].updated_at) + ' oleh ' + (meta[k].updated_by || '-') : ''">dashboard</span>
              <span v-else class="badge badge--muted">.env</span>
            </label>
            <button v-if="d.overridden[k] && can('superadmin')" class="btn btn--sm btn--ghost" :disabled="busy" :title="'Bawaan .env: ' + show(d.defaults[k])" @click="save([k])">
              ↺ .env
            </button>
          </div>
          <label v-if="type === 'bool'" class="row"><input :id="'s-' + k" v-model="form[k]" type="checkbox" :disabled="!can('superadmin')" /> {{ form[k] ? 'Ya' : 'Tidak' }}</label>
          <textarea v-else-if="type === 'textarea'" :id="'s-' + k" v-model="form[k]" class="input" rows="2" maxlength="300" style="font-family: inherit" :disabled="!can('superadmin')"></textarea>
          <input v-else :id="'s-' + k" v-model="form[k]" class="input" :type="type === 'number' ? 'number' : 'text'" step="any" :disabled="!can('superadmin')" />
          <p class="hint">{{ help }}</p>
        </div>
      </div>
      <div class="card adm-panel">
        <h3>Sistem (dari .env, hanya baca)</h3>
        <dl class="adm-kv">
          <dt>Lingkungan</dt><dd>{{ d.system.env || 'development' }}</dd>
          <dt>URL publik</dt><dd>{{ d.system.public_url }}</dd>
          <dt>DOKU</dt>
          <dd>
            <span class="badge" :class="d.system.doku_configured ? 'badge--ok' : 'badge--err'">{{ d.system.doku_configured ? 'terkonfigurasi' : 'belum diisi' }}</span>
            {{ d.system.doku_env || 'sandbox' }} · batas bayar {{ d.system.doku_due_minutes }} menit
          </dd>
          <dt>Cookie Secure</dt><dd>{{ d.system.cookie_secure ? 'ya' : 'tidak' }}</dd>
          <dt>Trust proxy</dt><dd>{{ d.system.trust_proxy ? 'ya (X-Forwarded-For)' : 'tidak' }}</dd>
        </dl>
        <p class="hint">Kunci DOKU & database diubah di <code>.env</code> server lalu <code>make deploy</code>.</p>
      </div>
    </div>
    <div v-if="can('superadmin')" class="adm-savebar" :class="{ on: dirty }">
      <span>{{ Object.keys(changed).length }} perubahan belum disimpan</span>
      <button class="btn" :disabled="busy" @click="fill(d)">Batal</button>
      <button class="btn btn--primary" :disabled="busy || !dirty" @click="save()">Simpan pengaturan</button>
    </div>
  </template>
</template>

<style>
.adm-field + .adm-field { margin-top: 6px; }
.adm-field .label .badge { margin-left: 6px; font-weight: 600; font-size: 10.5px; }
.adm-savebar { position: sticky; bottom: 12px; display: flex; gap: 8px; align-items: center; justify-content: flex-end; background: #fff; border: 1px solid var(--line); box-shadow: var(--shadow); border-radius: 10px; padding: 10px 14px; margin-top: 8px; opacity: 0.6; }
.adm-savebar.on { opacity: 1; border-color: var(--accent); }
.adm-savebar span { margin-right: auto; font-size: 13.5px; color: var(--ink-2); }
</style>
