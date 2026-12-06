<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { adminApi, can, notify, relTime, hoursLabel, ORDER_STATUS, GRANT_SOURCE, ACTION_LABEL } from '../../lib/admin.js'
import { rupiah, fmtDate } from '../../lib/account.js'

const route = useRoute()
const id = computed(() => route.params.id)
const d = ref(null)
const error = ref('')
const busy = ref(false)
const tab = ref('orders')

// form
const note = ref('')
const name = ref('')
const grant = ref({ hours: 24, note: '' })
const until = ref({ at: '', note: '' })
const newPass = ref('')
const blockReason = ref('')

function fill(r) {
  d.value = r
  note.value = r.user.note || ''
  name.value = r.user.name || ''
}

async function load() {
  error.value = ''
  try {
    fill(await adminApi('GET', `/users/${id.value}`))
  } catch (e) {
    error.value = e.message
  }
}
onMounted(load)

async function act(method, path, body, okMsg) {
  busy.value = true
  try {
    fill(await adminApi(method, `/users/${id.value}${path}`, body))
    notify(okMsg)
    return true
  } catch (e) {
    notify(e.message, 'err')
    return false
  } finally {
    busy.value = false
  }
}

const u = computed(() => d.value?.user)
const presets = [
  [24, '1 hari'],
  [168, '7 hari'],
  [672, '28 hari'],
  [720, '30 hari'],
]

async function doGrant() {
  if (await act('POST', '/grant', { hours: Number(grant.value.hours), note: grant.value.note }, 'Akses penuh ditambahkan.'))
    grant.value.note = ''
}
async function doSetUntil() {
  if (!until.value.at) return notify('Pilih tanggal & jam.', 'err')
  const at = new Date(until.value.at).toISOString()
  if (await act('POST', '/access', { until: at, note: until.value.note }, 'Akhir akses diperbarui.')) until.value.note = ''
}
async function doRevoke() {
  const reason = prompt('Cabut akses penuh pengguna ini sekarang? Tulis alasannya:')
  if (!reason) return
  await act('POST', '/access', { until: null, note: reason }, 'Akses penuh dicabut.')
}
async function doBlock(disabled) {
  if (disabled && !confirm(`Blokir ${u.value.email}? Pengguna langsung keluar dan tidak bisa masuk.`)) return
  if (await act('POST', '/disable', { disabled, reason: blockReason.value }, disabled ? 'Pengguna diblokir.' : 'Blokir dibuka.'))
    blockReason.value = ''
}
async function doLogout() {
  if (confirm('Keluarkan pengguna dari semua perangkat?')) await act('POST', '/logout', undefined, 'Semua sesi pengguna dihapus.')
}
async function doPassword() {
  if (await act('POST', '/password', { password: newPass.value }, 'Password diganti; sampaikan ke pengguna lewat jalur aman.'))
    newPass.value = ''
}
async function saveProfile() {
  await act('PATCH', '', { name: name.value, note: note.value }, 'Tersimpan.')
}
</script>

<template>
  <p><RouterLink to="/admin/pengguna">← Semua pengguna</RouterLink></p>
  <div v-if="error" class="alert alert--err">{{ error }}</div>
  <div v-else-if="!d" class="muted">Memuat…</div>
  <template v-else>
    <div class="adm-grid2">
      <div class="card adm-panel">
        <h3>
          {{ u.email }}
          <span v-if="u.disabled_at" class="badge badge--err">Diblokir</span>
          <span v-if="u.premium" class="badge badge--ok">AKSES PENUH</span>
          <span v-else class="badge badge--muted">GRATIS</span>
        </h3>
        <dl class="adm-kv">
          <dt>ID</dt>
          <dd>#{{ u.id }}</dd>
          <dt>Akses penuh</dt>
          <dd>
            <template v-if="u.premium_until">
              {{ u.premium ? 'aktif s.d.' : 'berakhir' }} {{ fmtDate(u.premium_until) }} ({{ relTime(u.premium_until) }})
            </template>
            <template v-else>belum pernah</template>
          </dd>
          <dt>Kuota gratis hari ini</dt>
          <dd>{{ u.free_used_today }} / {{ d.free.daily_downloads }} terpakai</dd>
          <dt>Daftar</dt>
          <dd>{{ fmtDate(u.created_at) }}</dd>
          <dt>Terakhir masuk</dt>
          <dd>{{ fmtDate(u.last_login_at) }}</dd>
          <dt>Sesi aktif</dt>
          <dd>{{ u.sessions }} perangkat</dd>
          <dt v-if="u.disabled_at">Diblokir</dt>
          <dd v-if="u.disabled_at">{{ fmtDate(u.disabled_at) }}</dd>
        </dl>
        <label class="label">Nama</label>
        <input v-model="name" class="input" :disabled="!can('support')" maxlength="80" />
        <label class="label">Catatan internal (tidak terlihat pengguna)</label>
        <textarea v-model="note" class="input" rows="3" maxlength="1000" style="font-family: inherit"></textarea>
        <div class="row" style="margin-top: 8px">
          <button class="btn btn--sm btn--primary" :disabled="busy" @click="saveProfile">Simpan nama & catatan</button>
        </div>
      </div>

      <div>
        <div v-if="can('finance')" class="card adm-panel">
          <h3>Akses Penuh</h3>
          <label class="label">Tambah durasi (diperpanjang dari akhir akses yang masih aktif)</label>
          <div class="row" style="flex-wrap: wrap">
            <button v-for="p in presets" :key="p[0]" class="btn btn--sm" :class="{ active: grant.hours == p[0] }" @click="grant.hours = p[0]">
              {{ p[1] }}
            </button>
            <input v-model.number="grant.hours" class="input" type="number" min="1" style="width: 100px" /> <span class="muted">jam</span>
          </div>
          <div class="row" style="margin-top: 8px">
            <input v-model="grant.note" class="input grow" placeholder="Alasan, mis. transfer BCA 12/12 / kompensasi" maxlength="200" />
            <button class="btn btn--accent" :disabled="busy || !grant.note.trim()" @click="doGrant">+ Beri</button>
          </div>
          <label class="label" style="margin-top: 14px">Atur akhir akses secara langsung</label>
          <div class="row" style="flex-wrap: wrap">
            <input v-model="until.at" class="input" type="datetime-local" style="width: auto" />
            <input v-model="until.note" class="input grow" placeholder="Alasan" maxlength="200" />
            <button class="btn" :disabled="busy || !until.note.trim()" @click="doSetUntil">Atur</button>
          </div>
          <div class="row" style="margin-top: 12px">
            <button class="btn btn--sm btn--danger" :disabled="busy || !u.premium" @click="doRevoke">Cabut akses penuh sekarang</button>
          </div>
        </div>
        <div class="card adm-panel">
          <h3>Keamanan akun</h3>
          <div class="row" style="flex-wrap: wrap">
            <template v-if="!u.disabled_at">
              <input v-model="blockReason" class="input grow" placeholder="Alasan blokir (opsional)" />
              <button class="btn btn--danger" :disabled="busy" @click="doBlock(true)">Blokir</button>
            </template>
            <button v-else class="btn" :disabled="busy" @click="doBlock(false)">Buka blokir</button>
          </div>
          <div class="row" style="margin-top: 8px">
            <button class="btn btn--sm" :disabled="busy || !u.sessions" @click="doLogout">Keluarkan dari semua perangkat</button>
          </div>
          <label class="label">Set password baru (pengguna lupa password)</label>
          <div class="row">
            <input v-model="newPass" class="input grow" type="text" minlength="8" placeholder="min. 8 karakter" autocomplete="off" />
            <button class="btn btn--sm" :disabled="busy || newPass.length < 8" @click="doPassword">Ganti</button>
          </div>
        </div>
      </div>
    </div>

    <div class="card adm-panel">
      <div class="tabs">
        <button :class="{ on: tab === 'orders' }" @click="tab = 'orders'">Order ({{ d.orders.length }})</button>
        <button :class="{ on: tab === 'grants' }" @click="tab = 'grants'">Riwayat akses ({{ d.grants.length }})</button>
        <button :class="{ on: tab === 'downloads' }" @click="tab = 'downloads'">Unduhan ({{ d.downloads.length }})</button>
        <button :class="{ on: tab === 'audit' }" @click="tab = 'audit'">Log admin ({{ d.audit.length }})</button>
      </div>
      <div class="adm-table-wrap">
        <table v-if="tab === 'orders'" class="adm-table">
          <thead><tr><th>Invoice</th><th>Paket</th><th class="r">Jumlah</th><th>Status</th><th>Dibuat</th><th>Dibayar</th></tr></thead>
          <tbody>
            <tr v-for="o in d.orders" :key="o.id">
              <td class="mono">{{ o.invoice_number }}</td>
              <td>{{ o.plan_name }}</td>
              <td class="r">{{ rupiah(o.amount) }}</td>
              <td><span class="badge" :class="'badge--' + (ORDER_STATUS[o.status]?.[1] || 'muted')">{{ ORDER_STATUS[o.status]?.[0] }}</span> <span class="muted">{{ o.payment_channel }}</span></td>
              <td class="nw">{{ fmtDate(o.created_at) }}</td>
              <td class="nw">{{ fmtDate(o.paid_at) }}</td>
            </tr>
            <tr v-if="!d.orders.length"><td colspan="6" class="empty">Belum ada order.</td></tr>
          </tbody>
        </table>
        <table v-if="tab === 'grants'" class="adm-table">
          <thead><tr><th>Waktu</th><th>Sumber</th><th class="r">Durasi</th><th>Berlaku s.d.</th><th>Catatan</th><th>Oleh</th></tr></thead>
          <tbody>
            <tr v-for="g in d.grants" :key="g.id">
              <td class="nw">{{ fmtDate(g.created_at) }}</td>
              <td>{{ GRANT_SOURCE[g.source] }}<span v-if="g.order_id" class="muted"> #{{ g.order_id }}</span></td>
              <td class="r">{{ hoursLabel(g.hours) }}</td>
              <td class="nw">{{ fmtDate(g.valid_until) }}</td>
              <td>{{ g.note }}</td>
              <td class="muted">{{ g.admin_email || (g.source === 'order' ? 'DOKU' : 'CLI') }}</td>
            </tr>
            <tr v-if="!d.grants.length"><td colspan="6" class="empty">Belum ada riwayat akses.</td></tr>
          </tbody>
        </table>
        <table v-if="tab === 'downloads'" class="adm-table">
          <thead><tr><th>Waktu</th><th>Format</th><th class="r">Luas (m²)</th><th class="r">Fitur</th><th>Paket</th><th>IP</th></tr></thead>
          <tbody>
            <tr v-for="x in d.downloads" :key="x.id">
              <td class="nw">{{ fmtDate(x.created_at) }}</td>
              <td>{{ x.format.toUpperCase() }}</td>
              <td class="r">{{ Number(x.area_m2).toLocaleString('id-ID', { maximumFractionDigits: 1 }) }}</td>
              <td class="r">{{ x.features }}</td>
              <td><span class="badge" :class="x.premium ? 'badge--ok' : 'badge--muted'">{{ x.premium ? 'Penuh' : 'Gratis' }}</span></td>
              <td class="mono muted">{{ x.ip }}</td>
            </tr>
            <tr v-if="!d.downloads.length"><td colspan="6" class="empty">Belum ada unduhan.</td></tr>
          </tbody>
        </table>
        <table v-if="tab === 'audit'" class="adm-table">
          <thead><tr><th>Waktu</th><th>Admin</th><th>Aksi</th><th>Detail</th></tr></thead>
          <tbody>
            <tr v-for="a in d.audit" :key="a.id">
              <td class="nw">{{ fmtDate(a.created_at) }}</td>
              <td>{{ a.admin_email }}</td>
              <td>{{ ACTION_LABEL[a.action] || a.action }}</td>
              <td class="json">{{ JSON.stringify(a.detail) }}</td>
            </tr>
            <tr v-if="!d.audit.length"><td colspan="4" class="empty">Belum ada tindakan admin.</td></tr>
          </tbody>
        </table>
      </div>
    </div>
  </template>
</template>
