<script setup>
import { onMounted, reactive } from 'vue'
import { useList, num, relTime } from '../../lib/admin.js'
import { rupiah, fmtDate } from '../../lib/account.js'
import AdminPager from '../../components/admin/AdminPager.vue'

const f = reactive({ q: '', status: '', sort: '' })
const list = useList('/users', f)
onMounted(() => list.load(1))

const isPremium = (u) => u.premium
</script>

<template>
  <div class="card adm-panel">
    <div class="adm-filters">
      <input v-model="f.q" class="input q" type="search" placeholder="Cari email, nama, catatan…" />
      <select v-model="f.status" class="input">
        <option value="">Semua status</option>
        <option value="premium">Akses Penuh aktif</option>
        <option value="free">Gratis</option>
        <option value="disabled">Diblokir</option>
      </select>
      <select v-model="f.sort" class="input">
        <option value="">Terbaru mendaftar</option>
        <option value="last_login">Terakhir masuk</option>
        <option value="premium_until">Akhir akses penuh</option>
      </select>
    </div>
    <div v-if="list.error" class="alert alert--err">{{ list.error }}</div>
    <div class="adm-table-wrap">
      <table class="adm-table">
        <thead>
          <tr>
            <th>Pengguna</th>
            <th>Paket</th>
            <th class="r">Unduhan</th>
            <th class="r">Belanja</th>
            <th>Daftar</th>
            <th>Terakhir masuk</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="u in list.rows" :key="u.id" class="click" @click="$router.push('/admin/pengguna/' + u.id)">
            <td>
              <b>{{ u.email }}</b>
              <span v-if="u.disabled_at" class="badge badge--err" style="margin-left: 6px">Diblokir</span>
              <br /><span class="muted">{{ u.name || '—' }}<template v-if="u.note"> · 📝 {{ u.note.slice(0, 60) }}</template></span>
            </td>
            <td class="nw">
              <span v-if="isPremium(u)" class="badge badge--ok">PENUH</span>
              <span v-else class="badge badge--muted">GRATIS</span>
              <div v-if="u.premium_until" class="muted" style="font-size: 12px" :title="fmtDate(u.premium_until)">
                {{ isPremium(u) ? 's.d.' : 'habis' }} {{ relTime(u.premium_until) }}
              </div>
            </td>
            <td class="r">{{ num(u.downloads) }}</td>
            <td class="r">{{ u.spent ? rupiah(u.spent) : '-' }}</td>
            <td class="nw" :title="fmtDate(u.created_at)">{{ relTime(u.created_at) }}</td>
            <td class="nw muted" :title="fmtDate(u.last_login_at)">{{ u.last_login_at ? relTime(u.last_login_at) : '-' }}</td>
          </tr>
          <tr v-if="!list.loading && !list.rows.length"><td colspan="6" class="empty">Tidak ada pengguna.</td></tr>
        </tbody>
      </table>
    </div>
    <AdminPager :list="list" />
  </div>
</template>
