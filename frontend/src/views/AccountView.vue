<script setup>
// Halaman akun: status paket, riwayat pembayaran. DOKU mengarahkan kembali ke /akun?order=<id>;
// status selalu dicek ulang ke server (server bertanya ke DOKU), redirect browser tidak dipercaya.
import { onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import * as api from '../lib/api.js'
import { account, logout, openAuth, openPricing, refreshMe, rupiah, fmtDate } from '../lib/account.js'

const route = useRoute()
const router = useRouter()
const orders = ref([])
const checking = ref(null) // order hasil redirect DOKU
const err = ref('')

const STATUS = { pending: 'Menunggu pembayaran', paid: 'Lunas', expired: 'Kedaluwarsa', failed: 'Gagal' }

async function load() {
  if (!account.user) return
  try {
    orders.value = (await api.listOrders()).data
  } catch (e) {
    err.value = e.message
  }
}

async function checkReturn() {
  const id = route.query.order
  if (!id || !account.user) return
  checking.value = { id, status: 'checking' }
  // Notifikasi DOKU bisa sedikit terlambat: cek beberapa kali.
  for (let i = 0; i < 6; i++) {
    try {
      const o = await api.refreshOrder(id)
      checking.value = o
      if (o.status !== 'pending') break
    } catch (e) {
      checking.value = { id, status: 'error', error: e.message }
      break
    }
    await new Promise((r) => setTimeout(r, 2500))
  }
  await refreshMe()
  await load()
}

onMounted(async () => {
  await load()
  await checkReturn()
})
watch(
  () => account.user,
  async (u) => {
    if (u) {
      await load()
      await checkReturn()
    }
  },
)

async function doLogout() {
  await logout()
  orders.value = []
  router.push('/')
}
</script>

<template>
  <div class="page">
    <h1>Akun Saya</h1>

    <div v-if="!account.loaded" class="hint">Memuat…</div>
    <div v-else-if="!account.accounts" class="alert alert--info">Server berjalan tanpa database — fitur akun nonaktif (mode pengembangan).</div>
    <div v-else-if="!account.user" class="card box">
      <p>Masuk untuk melihat paket dan riwayat pembayaran.</p>
      <div class="row">
        <button class="btn btn--primary" @click="openAuth('login')">Masuk</button>
        <button class="btn" @click="openAuth('register')">Daftar gratis</button>
      </div>
    </div>

    <template v-else>
      <div v-if="checking" class="alert" :class="checking.status === 'paid' ? 'alert--ok' : checking.status === 'pending' || checking.status === 'checking' ? 'alert--info' : 'alert--err'" style="margin-bottom: 16px">
        <template v-if="checking.status === 'checking'">Memeriksa status pembayaran…</template>
        <template v-else-if="checking.status === 'paid'">✓ Pembayaran {{ checking.invoice_number }} berhasil. Akses Penuh aktif.</template>
        <template v-else-if="checking.status === 'pending'">
          Pembayaran {{ checking.invoice_number }} belum kami terima. Bila sudah membayar, status akan diperbarui otomatis dalam beberapa menit.
        </template>
        <template v-else-if="checking.status === 'error'">{{ checking.error }}</template>
        <template v-else>Pembayaran {{ checking.invoice_number }}: {{ STATUS[checking.status] || checking.status }}.</template>
      </div>

      <div class="card box">
        <div class="row" style="flex-wrap: wrap">
          <div class="grow">
            <div class="who">{{ account.user.name || account.user.email }}</div>
            <div v-if="account.user.name" class="hint" style="margin: 0">{{ account.user.email }}</div>
          </div>
          <button class="btn btn--sm" @click="doLogout">Keluar</button>
        </div>
        <hr />
        <div v-if="account.plan.premium">
          <span class="badge badge--ok">AKSES PENUH</span>
          aktif sampai <b>{{ fmtDate(account.plan.premium_until) }}</b>
          <p class="hint">Download sepuasnya, luas polygon tanpa batas. Membeli paket lagi akan menambah durasi.</p>
          <button class="btn btn--sm" @click="openPricing()">Perpanjang akses</button>
        </div>
        <div v-else>
          <span class="badge badge--warn">GRATIS</span>
          Sisa download hari ini: <b>{{ account.usage?.downloads_left ?? account.free.daily_downloads }}</b> dari
          {{ account.free.daily_downloads }} · luas maksimal &lt; {{ account.free.max_area_m2 }} m²
          <p v-if="account.plan.premium_until" class="hint">Akses Penuh terakhir berakhir {{ fmtDate(account.plan.premium_until) }}.</p>
          <button class="btn btn--accent" style="margin-top: 8px" @click="openPricing()">⚡ Buka Akses Penuh</button>
        </div>
      </div>

      <h3 style="margin-top: 28px">Riwayat pembayaran</h3>
      <div v-if="err" class="alert alert--err">{{ err }}</div>
      <p v-if="!orders.length" class="hint">Belum ada pembayaran.</p>
      <div v-else class="card table-wrap">
        <table>
          <thead>
            <tr><th>Tanggal</th><th>Invoice</th><th>Paket</th><th>Jumlah</th><th>Status</th></tr>
          </thead>
          <tbody>
            <tr v-for="o in orders" :key="o.id">
              <td>{{ fmtDate(o.created_at) }}</td>
              <td class="mono">{{ o.invoice_number }}</td>
              <td>{{ o.plan_name }}</td>
              <td>{{ rupiah(o.amount) }}</td>
              <td>
                <span class="badge" :class="{ 'badge--ok': o.status === 'paid', 'badge--warn': o.status === 'pending', 'badge--err': o.status === 'failed' || o.status === 'expired' }">
                  {{ STATUS[o.status] || o.status }}
                </span>
                <a v-if="o.payment_url" :href="o.payment_url" class="paylink">Bayar</a>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </div>
</template>

<style scoped>
.box { padding: 18px 20px; max-width: 640px; }
.who { font-weight: 700; font-size: 16px; }
hr { border: 0; border-top: 1px solid var(--line); margin: 14px 0; }
.table-wrap { overflow-x: auto; }
table { width: 100%; border-collapse: collapse; font-size: 13.5px; }
th, td { text-align: left; padding: 9px 12px; border-bottom: 1px solid var(--line); white-space: nowrap; }
th { color: var(--ink-3); font-weight: 600; font-size: 12px; }
.paylink { margin-left: 8px; font-size: 12.5px; }
</style>
