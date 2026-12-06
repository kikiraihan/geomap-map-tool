<script setup>
import { onMounted, ref } from 'vue'
import { adminApi, adminState, notify, relTime, ROLE_LABEL } from '../../lib/admin.js'
import { fmtDate } from '../../lib/account.js'

const rows = ref([])
const error = ref('')
const busy = ref(false)
const form = ref(null)

async function load() {
  try {
    rows.value = (await adminApi('GET', '/admins')).data
  } catch (e) {
    error.value = e.message
  }
}
onMounted(load)

async function run(fn, msg) {
  busy.value = true
  try {
    rows.value = (await fn()).data
    notify(msg)
    return true
  } catch (e) {
    notify(e.message, 'err')
    return false
  } finally {
    busy.value = false
  }
}

async function create() {
  if (await run(() => adminApi('POST', '/admins', form.value), 'Admin dibuat. Sampaikan password lewat jalur aman.')) form.value = null
}
const patch = (a, body, msg) => run(() => adminApi('PATCH', `/admins/${a.id}`, body), msg)
function setRole(a, role) {
  if (role !== a.role) patch(a, { role }, `Peran ${a.email} → ${ROLE_LABEL[role]}`)
}
function resetPass(a) {
  const p = prompt(`Password baru untuk ${a.email} (min. 10 karakter):`)
  if (p) patch(a, { password: p }, 'Password diganti; sesi admin tersebut diakhiri.')
}
function toggle(a) {
  const dis = !a.disabled_at
  if (dis && !confirm(`Nonaktifkan ${a.email}? Sesinya langsung berakhir.`)) return
  patch(a, { disabled: dis }, dis ? 'Admin dinonaktifkan.' : 'Admin diaktifkan.')
}
</script>

<template>
  <div v-if="error" class="alert alert--err">{{ error }}</div>
  <div class="card adm-panel">
    <h3>
      Akun Admin
      <span class="grow"></span>
      <button class="btn btn--sm btn--primary" @click="form = { email: '', name: '', role: 'support', password: '' }">+ Admin baru</button>
    </h3>
    <ul class="hint" style="margin-top: 0">
      <li><b>Support</b>: lihat semua data, catatan & blokir pengguna, reset password, paksa keluar.</li>
      <li><b>Keuangan</b>: + beri/ubah/cabut Akses Penuh, cek status order DOKU, ubah paket & harga.</li>
      <li><b>Superadmin</b>: + pengaturan aplikasi & kelola akun admin.</li>
    </ul>
    <div class="adm-table-wrap">
      <table class="adm-table">
        <thead><tr><th>Admin</th><th>Peran</th><th>Status</th><th>Terakhir masuk</th><th>Dibuat</th><th></th></tr></thead>
        <tbody>
          <tr v-for="a in rows" :key="a.id">
            <td>
              <b>{{ a.email }}</b> <span v-if="a.id === adminState.admin?.id" class="badge badge--blue">Anda</span><br />
              <span class="muted">{{ a.name || '—' }}</span>
            </td>
            <td>
              <select class="input" style="width: auto" :value="a.role" :disabled="busy || a.id === adminState.admin?.id" @change="setRole(a, $event.target.value)">
                <option v-for="(l, k) in ROLE_LABEL" :key="k" :value="k">{{ l }}</option>
              </select>
            </td>
            <td>
              <span class="badge" :class="a.disabled_at ? 'badge--err' : 'badge--ok'">{{ a.disabled_at ? 'Nonaktif' : 'Aktif' }}</span>
              <div class="muted" style="font-size: 12px">{{ a.sessions }} sesi</div>
            </td>
            <td class="nw" :title="fmtDate(a.last_login_at)">{{ a.last_login_at ? relTime(a.last_login_at) : '-' }}</td>
            <td class="nw">{{ fmtDate(a.created_at) }}</td>
            <td class="r nw">
              <button class="btn btn--sm" :disabled="busy" @click="resetPass(a)">Password</button>
              <button v-if="a.id !== adminState.admin?.id" class="btn btn--sm" :class="{ 'btn--danger': !a.disabled_at }" :disabled="busy" @click="toggle(a)">
                {{ a.disabled_at ? 'Aktifkan' : 'Nonaktifkan' }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>

  <div v-if="form" class="modal-backdrop" @click.self="form = null">
    <form class="modal" style="width: min(460px, 100%)" @submit.prevent="create">
      <header><h3>Admin baru</h3></header>
      <div class="body">
        <label class="label">Email</label>
        <input v-model="form.email" class="input" type="email" required autocomplete="off" />
        <label class="label">Nama</label>
        <input v-model="form.name" class="input" maxlength="80" />
        <label class="label">Peran</label>
        <select v-model="form.role" class="input">
          <option v-for="(l, k) in ROLE_LABEL" :key="k" :value="k">{{ l }}</option>
        </select>
        <label class="label">Password awal (min. 10 karakter)</label>
        <input v-model="form.password" class="input" type="text" minlength="10" required autocomplete="new-password" />
        <p class="hint">Minta admin baru mengganti password di halaman Profil setelah masuk.</p>
      </div>
      <footer>
        <button type="button" class="btn" @click="form = null">Batal</button>
        <button class="btn btn--primary" :disabled="busy">Buat</button>
      </footer>
    </form>
  </div>
</template>
