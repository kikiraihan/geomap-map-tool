<script setup>
import { computed, onMounted, ref } from 'vue'
import { adminApi, num, fmtDay, relTime } from '../../lib/admin.js'
import { rupiah, fmtDate } from '../../lib/account.js'

const d = ref(null)
const error = ref('')
const metric = ref('revenue')

async function load() {
  try {
    d.value = await adminApi('GET', '/overview')
  } catch (e) {
    error.value = e.message
  }
}
onMounted(load)

const s = computed(() => d.value?.stats || {})
const chart = computed(() => {
  const rows = d.value?.series || []
  const max = Math.max(1, ...rows.map((r) => Number(r[metric.value]) || 0))
  return rows.map((r) => ({ day: r.day, v: Number(r[metric.value]) || 0, h: ((Number(r[metric.value]) || 0) / max) * 100 }))
})
const fmtMetric = (v) => (metric.value === 'revenue' ? rupiah(v) : num(v))
</script>

<template>
  <div v-if="error" class="alert alert--err">{{ error }}</div>
  <div v-else-if="!d" class="muted">Memuat…</div>
  <template v-else>
    <div v-for="w in d.warnings || []" :key="w" class="alert alert--warn" style="margin-bottom: 10px">⚠ {{ w }}</div>

    <div class="adm-cards">
      <div class="card adm-stat">
        <div class="k">Pendapatan hari ini</div>
        <div class="v">{{ rupiah(s.revenue_today) }}</div>
        <div class="s">7 hari {{ rupiah(s.revenue_7d) }} · 30 hari {{ rupiah(s.revenue_30d) }}</div>
      </div>
      <div class="card adm-stat">
        <div class="k">Total pendapatan</div>
        <div class="v">{{ rupiah(s.revenue_total) }}</div>
        <div class="s">{{ num(s.orders_paid_30d) }} order lunas (30 hari) · {{ num(s.orders_pending) }} menunggu</div>
      </div>
      <div class="card adm-stat">
        <div class="k">Pengguna</div>
        <div class="v">{{ num(s.users_total) }}</div>
        <div class="s">+{{ num(s.users_today) }} hari ini · +{{ num(s.users_7d) }} 7 hari</div>
      </div>
      <div class="card adm-stat">
        <div class="k">Akses Penuh aktif</div>
        <div class="v">{{ num(s.premium_active) }}</div>
        <div class="s">{{ num(s.users_disabled) }} akun diblokir</div>
      </div>
      <div class="card adm-stat">
        <div class="k">Unduhan hari ini</div>
        <div class="v">{{ num(s.downloads_today) }}</div>
        <div class="s">{{ num(s.downloads_today_premium) }} premium · {{ num(s.downloads_7d) }} dlm 7 hari</div>
      </div>
    </div>

    <div class="card adm-panel">
      <h3>
        14 hari terakhir
        <span class="grow"></span>
        <select v-model="metric" class="input" style="width: auto">
          <option value="revenue">Pendapatan</option>
          <option value="signups">Pendaftar baru</option>
          <option value="downloads">Unduhan</option>
        </select>
      </h3>
      <div class="adm-chart" role="img" :aria-label="'Grafik ' + metric">
        <div v-for="c in chart" :key="c.day" class="bar" :title="fmtDay(c.day) + ': ' + fmtMetric(c.v)">
          <span class="val">{{ c.v ? (metric === 'revenue' ? Math.round(c.v / 1000) + 'rb' : c.v) : '' }}</span>
          <span class="fill" :style="{ height: Math.max(c.h, c.v ? 3 : 0) + '%' }"></span>
          <span class="lbl">{{ fmtDay(c.day) }}</span>
        </div>
      </div>
    </div>

    <div class="adm-grid2">
      <div class="card adm-panel">
        <h3>Pembayaran terbaru <RouterLink to="/admin/order" class="btn btn--sm btn--ghost">semua →</RouterLink></h3>
        <table class="adm-table">
          <tbody>
            <tr v-for="o in d.recent_orders" :key="o.id" class="click" @click="$router.push('/admin/pengguna/' + o.user_id)">
              <td>
                {{ o.email }}<br /><span class="muted">{{ o.plan_name }} · {{ o.payment_channel || '-' }}</span>
              </td>
              <td class="r">
                <b>{{ rupiah(o.amount) }}</b><br /><span class="muted" :title="fmtDate(o.paid_at)">{{ relTime(o.paid_at) }}</span>
              </td>
            </tr>
            <tr v-if="!d.recent_orders.length"><td class="empty">Belum ada pembayaran.</td></tr>
          </tbody>
        </table>
      </div>
      <div class="card adm-panel">
        <h3>Pendaftar terbaru <RouterLink to="/admin/pengguna" class="btn btn--sm btn--ghost">semua →</RouterLink></h3>
        <table class="adm-table">
          <tbody>
            <tr v-for="u in d.new_users" :key="u.id" class="click" @click="$router.push('/admin/pengguna/' + u.id)">
              <td>
                {{ u.email }}<br /><span class="muted">{{ u.name || '—' }}</span>
              </td>
              <td class="r">
                <span v-if="u.premium_until && new Date(u.premium_until) > new Date()" class="badge badge--ok">PENUH</span>
                <br /><span class="muted" :title="fmtDate(u.created_at)">{{ relTime(u.created_at) }}</span>
              </td>
            </tr>
            <tr v-if="!d.new_users.length"><td class="empty">Belum ada pengguna.</td></tr>
          </tbody>
        </table>
      </div>
    </div>
    <p class="hint">Lingkungan: {{ d.env || 'development' }} · DOKU: {{ d.doku_env || 'sandbox' }}. Tanggal dihitung WIB.</p>
  </template>
</template>

<style>
.adm-chart { display: flex; align-items: stretch; gap: 6px; height: 200px; padding-top: 18px; }
.adm-chart .bar { flex: 1; display: flex; flex-direction: column; justify-content: flex-end; align-items: center; position: relative; min-width: 0; }
.adm-chart .fill { width: 100%; max-width: 38px; background: var(--brand-2); border-radius: 4px 4px 0 0; }
.adm-chart .bar:hover .fill { background: var(--accent); }
.adm-chart .val { font-size: 10.5px; color: var(--ink-3); margin-bottom: 2px; white-space: nowrap; }
.adm-chart .lbl { font-size: 10.5px; color: var(--ink-3); margin-top: 4px; white-space: nowrap; }
</style>
