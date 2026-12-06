<script setup>
import { onMounted, reactive, ref } from 'vue'
import { useList, adminApi, can, notify, num, relTime, ORDER_STATUS } from '../../lib/admin.js'
import { rupiah, fmtDate } from '../../lib/account.js'
import AdminPager from '../../components/admin/AdminPager.vue'

const f = reactive({ q: '', status: '' })
const list = useList('/orders', f)
onMounted(() => list.load(1))
const checking = ref(0)

async function check(o) {
  checking.value = o.id
  try {
    const r = await adminApi('POST', `/orders/${o.id}/refresh`)
    Object.assign(o, r.order)
    notify(r.message || `Status: ${ORDER_STATUS[r.order.status]?.[0]} (${r.order.gateway_status || '-'})`, r.message ? 'warn' : 'ok')
  } catch (e) {
    notify(e.message, 'err')
  } finally {
    checking.value = 0
  }
}
</script>

<template>
  <div v-if="list.extra.summary" class="adm-cards">
    <div class="card adm-stat">
      <div class="k">Lunas (sesuai filter)</div>
      <div class="v">{{ rupiah(list.extra.summary.paid_amount) }}</div>
      <div class="s">{{ num(list.extra.summary.paid) }} order</div>
    </div>
    <div class="card adm-stat">
      <div class="k">Menunggu pembayaran</div>
      <div class="v">{{ num(list.extra.summary.pending) }}</div>
      <div class="s">dicek otomatis ke DOKU tiap ±2 menit</div>
    </div>
  </div>
  <div class="card adm-panel">
    <div class="adm-filters">
      <input v-model="f.q" class="input q" type="search" placeholder="Cari invoice atau email…" />
      <select v-model="f.status" class="input">
        <option value="">Semua status</option>
        <option v-for="(v, k) in ORDER_STATUS" :key="k" :value="k">{{ v[0] }}</option>
      </select>
    </div>
    <div v-if="list.error" class="alert alert--err">{{ list.error }}</div>
    <div class="adm-table-wrap">
      <table class="adm-table">
        <thead>
          <tr>
            <th>Invoice</th>
            <th>Pengguna</th>
            <th>Paket</th>
            <th class="r">Jumlah</th>
            <th>Status</th>
            <th>Dibuat</th>
            <th>Dibayar</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="o in list.rows" :key="o.id">
            <td class="mono nw">{{ o.invoice_number }}</td>
            <td><RouterLink :to="'/admin/pengguna/' + o.user_id">{{ o.email }}</RouterLink></td>
            <td>{{ o.plan_name }}</td>
            <td class="r">{{ rupiah(o.amount) }}</td>
            <td class="nw">
              <span class="badge" :class="'badge--' + (ORDER_STATUS[o.status]?.[1] || 'muted')">{{ ORDER_STATUS[o.status]?.[0] }}</span>
              <div class="muted" style="font-size: 12px">{{ o.gateway_status }} {{ o.payment_channel }}</div>
            </td>
            <td class="nw" :title="fmtDate(o.created_at)">{{ relTime(o.created_at) }}</td>
            <td class="nw">{{ fmtDate(o.paid_at) }}</td>
            <td class="r">
              <button v-if="can('finance') && o.status !== 'paid'" class="btn btn--sm" :disabled="checking === o.id" @click="check(o)"
                :title="'Terakhir dicek: ' + fmtDate(o.last_checked_at)">
                {{ checking === o.id ? '…' : 'Cek DOKU' }}
              </button>
            </td>
          </tr>
          <tr v-if="!list.loading && !list.rows.length"><td colspan="8" class="empty">Tidak ada order.</td></tr>
        </tbody>
      </table>
    </div>
    <AdminPager :list="list" />
  </div>
</template>
