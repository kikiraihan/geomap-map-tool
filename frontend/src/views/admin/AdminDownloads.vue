<script setup>
import { onMounted, reactive } from 'vue'
import { useList, num } from '../../lib/admin.js'
import { fmtDate } from '../../lib/account.js'
import AdminPager from '../../components/admin/AdminPager.vue'

const f = reactive({ q: '', plan: '', format: '' })
const list = useList('/downloads', f)
onMounted(() => list.load(1))
const FORMATS = ['shp', 'kml', 'geojson', 'csv']
</script>

<template>
  <div v-if="list.extra.formats_30d?.length" class="adm-cards">
    <div v-for="x in list.extra.formats_30d" :key="x.format" class="card adm-stat">
      <div class="k">{{ x.format.toUpperCase() }} · 30 hari</div>
      <div class="v">{{ num(x.total) }}</div>
      <div class="s">{{ num(x.today) }} hari ini · {{ num(x.premium) }} premium</div>
    </div>
  </div>
  <div class="card adm-panel">
    <div class="adm-filters">
      <input v-model="f.q" class="input q" type="search" placeholder="Cari email atau IP…" />
      <select v-model="f.plan" class="input">
        <option value="">Semua paket</option>
        <option value="free">Gratis</option>
        <option value="premium">Akses Penuh</option>
      </select>
      <select v-model="f.format" class="input">
        <option value="">Semua format</option>
        <option v-for="x in FORMATS" :key="x" :value="x">{{ x.toUpperCase() }}</option>
      </select>
    </div>
    <div v-if="list.error" class="alert alert--err">{{ list.error }}</div>
    <div class="adm-table-wrap">
      <table class="adm-table">
        <thead>
          <tr><th>Waktu</th><th>Pengguna</th><th>Format</th><th class="r">Luas (m²)</th><th class="r">Fitur</th><th>Paket</th><th>IP</th></tr>
        </thead>
        <tbody>
          <tr v-for="x in list.rows" :key="x.id">
            <td class="nw">{{ fmtDate(x.created_at) }}</td>
            <td><RouterLink :to="'/admin/pengguna/' + x.user_id">{{ x.email }}</RouterLink></td>
            <td>{{ x.format.toUpperCase() }}</td>
            <td class="r">{{ Number(x.area_m2).toLocaleString('id-ID', { maximumFractionDigits: 1 }) }}</td>
            <td class="r">{{ x.features }}</td>
            <td><span class="badge" :class="x.premium ? 'badge--ok' : 'badge--muted'">{{ x.premium ? 'Penuh' : 'Gratis' }}</span></td>
            <td class="mono muted">{{ x.ip }}</td>
          </tr>
          <tr v-if="!list.loading && !list.rows.length"><td colspan="7" class="empty">Belum ada unduhan.</td></tr>
        </tbody>
      </table>
    </div>
    <AdminPager :list="list" />
  </div>
</template>
