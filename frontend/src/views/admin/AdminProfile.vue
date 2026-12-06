<script setup>
import { ref } from 'vue'
import { adminApi, adminState, notify, ROLE_LABEL } from '../../lib/admin.js'

const cur = ref('')
const next = ref('')
const again = ref('')
const busy = ref(false)

async function change() {
  if (next.value !== again.value) return notify('Konfirmasi password tidak sama.', 'err')
  busy.value = true
  try {
    await adminApi('POST', '/auth/password', { current: cur.value, new: next.value })
    cur.value = next.value = again.value = ''
    notify('Password diganti. Sesi di perangkat lain diakhiri.')
  } catch (e) {
    notify(e.message, 'err')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="adm-grid2">
    <div class="card adm-panel">
      <h3>Profil admin</h3>
      <dl class="adm-kv">
        <dt>Email</dt><dd>{{ adminState.admin?.email }}</dd>
        <dt>Nama</dt><dd>{{ adminState.admin?.name || '—' }}</dd>
        <dt>Peran</dt><dd>{{ ROLE_LABEL[adminState.admin?.role] }}</dd>
      </dl>
      <p class="hint">Sesi admin berlaku 12 jam. Nama & peran diubah oleh superadmin di menu Akun Admin.</p>
    </div>
    <form class="card adm-panel" @submit.prevent="change">
      <h3>Ganti password</h3>
      <label class="label">Password sekarang</label>
      <input v-model="cur" class="input" type="password" autocomplete="current-password" required />
      <label class="label">Password baru (min. 10 karakter)</label>
      <input v-model="next" class="input" type="password" minlength="10" autocomplete="new-password" required />
      <label class="label">Ulangi password baru</label>
      <input v-model="again" class="input" type="password" minlength="10" autocomplete="new-password" required />
      <button class="btn btn--primary" style="margin-top: 12px" :disabled="busy">Simpan password</button>
    </form>
  </div>
</template>
