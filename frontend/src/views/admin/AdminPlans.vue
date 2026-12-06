<script setup>
import { onMounted, ref } from 'vue'
import { adminApi, can, notify, num, hoursLabel } from '../../lib/admin.js'
import { rupiah } from '../../lib/account.js'

const plans = ref([])
const error = ref('')
const edit = ref(null) // salinan paket yang sedang diubah; isNew = paket baru
const busy = ref(false)

async function load() {
  try {
    plans.value = (await adminApi('GET', '/plans')).data
  } catch (e) {
    error.value = e.message
  }
}
onMounted(load)

function open(p) {
  edit.value = p
    ? { ...p, isNew: false }
    : { isNew: true, code: '', name: '', subtitle: '', price: 50000, duration_hours: 24, popular: false, active: true, sort: plans.value.length + 1 }
}

async function save() {
  busy.value = true
  const { isNew, sold, revenue, ...body } = edit.value
  body.price = Number(body.price)
  body.duration_hours = Number(body.duration_hours)
  body.sort = Number(body.sort)
  try {
    const r = isNew ? await adminApi('POST', '/plans', body) : await adminApi('PUT', `/plans/${body.code}`, (({ code, ...b }) => b)(body))
    plans.value = r.data
    edit.value = null
    notify('Paket disimpan. Harga baru berlaku untuk order berikutnya.')
  } catch (e) {
    notify(e.message, 'err')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div v-if="error" class="alert alert--err">{{ error }}</div>
  <div class="card adm-panel">
    <h3>
      Paket Akses Penuh
      <span class="grow"></span>
      <button v-if="can('finance')" class="btn btn--sm btn--primary" @click="open(null)">+ Paket baru</button>
    </h3>
    <p class="hint" style="margin-top: 0">
      Paket aktif tampil di modal "Akses Penuh" sesuai urutan. Paket yang pernah dibeli tidak bisa dihapus — nonaktifkan saja.
      Order lama tetap memakai harga saat dibeli.
    </p>
    <div class="adm-table-wrap">
      <table class="adm-table">
        <thead>
          <tr><th>#</th><th>Kode</th><th>Nama</th><th class="r">Harga</th><th class="r">Durasi</th><th>Status</th><th class="r">Terjual</th><th class="r">Pendapatan</th><th></th></tr>
        </thead>
        <tbody>
          <tr v-for="p in plans" :key="p.code">
            <td class="muted">{{ p.sort }}</td>
            <td class="mono">{{ p.code }}</td>
            <td>
              <b>{{ p.name }}</b> <span v-if="p.popular" class="badge badge--warn">Populer</span><br /><span class="muted">{{ p.subtitle }}</span>
            </td>
            <td class="r">{{ rupiah(p.price) }}</td>
            <td class="r">{{ hoursLabel(p.duration_hours) }}</td>
            <td><span class="badge" :class="p.active ? 'badge--ok' : 'badge--muted'">{{ p.active ? 'Aktif' : 'Nonaktif' }}</span></td>
            <td class="r">{{ num(p.sold) }}</td>
            <td class="r">{{ rupiah(p.revenue) }}</td>
            <td class="r"><button v-if="can('finance')" class="btn btn--sm" @click="open(p)">Ubah</button></td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>

  <div v-if="edit" class="modal-backdrop" @click.self="edit = null">
    <form class="modal" style="width: min(520px, 100%)" @submit.prevent="save">
      <header><h3>{{ edit.isNew ? 'Paket baru' : 'Ubah paket ' + edit.code }}</h3></header>
      <div class="body">
        <template v-if="edit.isNew">
          <label class="label">Kode (huruf kecil, tidak bisa diubah)</label>
          <input v-model="edit.code" class="input" required pattern="[a-z0-9_\-]{2,30}" placeholder="mis. quarterly" />
        </template>
        <label class="label">Nama</label>
        <input v-model="edit.name" class="input" required maxlength="80" placeholder="Akses Bulanan (28 Hari)" />
        <label class="label">Subjudul</label>
        <input v-model="edit.subtitle" class="input" maxlength="80" placeholder="Akses 28 Hari" />
        <div class="row">
          <div class="grow">
            <label class="label">Harga (Rp)</label>
            <input v-model.number="edit.price" class="input" type="number" min="1000" step="1000" required />
          </div>
          <div class="grow">
            <label class="label">Durasi (jam)</label>
            <input v-model.number="edit.duration_hours" class="input" type="number" min="1" required />
          </div>
          <div style="width: 90px">
            <label class="label">Urutan</label>
            <input v-model.number="edit.sort" class="input" type="number" />
          </div>
        </div>
        <p class="hint">{{ rupiah(edit.price) }} · {{ hoursLabel(Number(edit.duration_hours) || 0) }} (24 = 1 hari, 168 = 7 hari, 672 = 28 hari)</p>
        <label class="row" style="margin-top: 10px"><input v-model="edit.popular" type="checkbox" /> Tandai "Paling Populer"</label>
        <label class="row" style="margin-top: 6px"><input v-model="edit.active" type="checkbox" /> Aktif (tampil & bisa dibeli)</label>
      </div>
      <footer>
        <button type="button" class="btn" @click="edit = null">Batal</button>
        <button class="btn btn--primary" :disabled="busy">Simpan</button>
      </footer>
    </form>
  </div>
</template>
