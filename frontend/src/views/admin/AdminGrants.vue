<script setup>
import { onMounted, reactive } from 'vue'
import { useList, hoursLabel, GRANT_SOURCE } from '../../lib/admin.js'
import { fmtDate } from '../../lib/account.js'
import AdminPager from '../../components/admin/AdminPager.vue'

const f = reactive({ q: '', source: '' })
const list = useList('/grants', f)
onMounted(() => list.load(1))
</script>

<template>
  <div class="card adm-panel">
    <p class="hint" style="margin-top: 0">
      Setiap penambahan/perubahan Akses Penuh: dari pembayaran DOKU, diberikan manual (dashboard/CLI), atau diubah/dicabut admin.
    </p>
    <div class="adm-filters">
      <input v-model="f.q" class="input q" type="search" placeholder="Cari email atau catatan…" />
      <select v-model="f.source" class="input">
        <option value="">Semua sumber</option>
        <option v-for="(v, k) in GRANT_SOURCE" :key="k" :value="k">{{ v }}</option>
      </select>
    </div>
    <div v-if="list.error" class="alert alert--err">{{ list.error }}</div>
    <div class="adm-table-wrap">
      <table class="adm-table">
        <thead>
          <tr><th>Waktu</th><th>Pengguna</th><th>Sumber</th><th class="r">Durasi</th><th>Berlaku</th><th>Catatan</th><th>Oleh</th></tr>
        </thead>
        <tbody>
          <tr v-for="g in list.rows" :key="g.id">
            <td class="nw">{{ fmtDate(g.created_at) }}</td>
            <td><RouterLink :to="'/admin/pengguna/' + g.user_id">{{ g.email }}</RouterLink></td>
            <td class="nw">
              <span class="badge" :class="{ order: 'badge--ok', manual: 'badge--blue', adjust: 'badge--warn' }[g.source]">{{ GRANT_SOURCE[g.source] }}</span>
              <span v-if="g.order_id" class="muted"> #{{ g.order_id }}</span>
            </td>
            <td class="r">{{ hoursLabel(g.hours) }}</td>
            <td class="nw muted">{{ fmtDate(g.valid_from) }} → {{ fmtDate(g.valid_until) }}</td>
            <td>{{ g.note }}</td>
            <td class="muted">{{ g.admin_email || (g.source === 'order' ? 'DOKU' : 'CLI') }}</td>
          </tr>
          <tr v-if="!list.loading && !list.rows.length"><td colspan="7" class="empty">Belum ada riwayat.</td></tr>
        </tbody>
      </table>
    </div>
    <AdminPager :list="list" />
  </div>
</template>
