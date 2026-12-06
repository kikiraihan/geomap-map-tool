<script setup>
import { onMounted, reactive } from 'vue'
import { useList, ACTION_LABEL } from '../../lib/admin.js'
import { fmtDate } from '../../lib/account.js'
import AdminPager from '../../components/admin/AdminPager.vue'

const f = reactive({ q: '', action: '' })
const list = useList('/audit', f)
onMounted(() => list.load(1))

const GROUPS = { 'user.': 'Pengguna', 'order.': 'Order', 'plan.': 'Paket', 'settings.': 'Pengaturan', 'admin.': 'Admin' }
const TARGET_LINK = { user: (id) => '/admin/pengguna/' + id }
</script>

<template>
  <div class="card adm-panel">
    <div class="adm-filters">
      <input v-model="f.q" class="input q" type="search" placeholder="Cari email admin, ID target, isi detail…" />
      <select v-model="f.action" class="input">
        <option value="">Semua aksi</option>
        <option v-for="(l, k) in GROUPS" :key="k" :value="k">{{ l }}</option>
        <option disabled>──────────</option>
        <option v-for="(l, k) in ACTION_LABEL" :key="k" :value="k">{{ l }}</option>
      </select>
    </div>
    <div v-if="list.error" class="alert alert--err">{{ list.error }}</div>
    <div class="adm-table-wrap">
      <table class="adm-table">
        <thead><tr><th>Waktu</th><th>Admin</th><th>Aksi</th><th>Target</th><th>Detail</th><th>IP</th></tr></thead>
        <tbody>
          <tr v-for="a in list.rows" :key="a.id">
            <td class="nw">{{ fmtDate(a.created_at) }}</td>
            <td>{{ a.admin_email || '—' }}</td>
            <td class="nw">
              <span :class="{ 'badge badge--err': a.action === 'admin.login_failed' }">{{ ACTION_LABEL[a.action] || a.action }}</span>
            </td>
            <td class="nw">
              <RouterLink v-if="TARGET_LINK[a.target_type] && a.target_id" :to="TARGET_LINK[a.target_type](a.target_id)">{{ a.target_type }} #{{ a.target_id }}</RouterLink>
              <span v-else class="muted">{{ a.target_type }} {{ a.target_id }}</span>
            </td>
            <td class="json">{{ Object.keys(a.detail || {}).length ? JSON.stringify(a.detail) : '' }}</td>
            <td class="mono muted">{{ a.ip }}</td>
          </tr>
          <tr v-if="!list.loading && !list.rows.length"><td colspan="6" class="empty">Belum ada catatan.</td></tr>
        </tbody>
      </table>
    </div>
    <AdminPager :list="list" />
  </div>
</template>
