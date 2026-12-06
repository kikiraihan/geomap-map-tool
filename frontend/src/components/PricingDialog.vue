<script setup>
// Dialog paket: Gratis vs Akses Penuh (Harian / Mingguan / Bulanan) — bayar lewat DOKU Checkout.
import { computed, onMounted, ref } from 'vue'
import * as api from '../lib/api.js'
import { account, ui, openAuth, rupiah, fmtDate } from '../lib/account.js'

const plans = ref([])
const pick = ref('')
const busy = ref(false)
const err = ref('')
const loading = ref(true)

onMounted(async () => {
  try {
    const res = await api.getPlans()
    plans.value = res.data
    pick.value = (res.data.find((p) => p.code === 'daily') || res.data[0])?.code || ''
  } catch (e) {
    err.value = e.message
  } finally {
    loading.value = false
  }
})

const free = computed(() => account.free)
const maxArea = computed(() => Number(free.value.max_area_m2 || 0).toLocaleString('id-ID'))

function close() {
  ui.pricing = false
  ui.pricingNote = ''
}

async function buy() {
  err.value = ''
  if (!account.user) {
    openAuth('register', () => (ui.pricing = true))
    return
  }
  busy.value = true
  try {
    const res = await api.createOrder(pick.value)
    window.location.href = res.payment_url // halaman pembayaran DOKU
  } catch (e) {
    err.value = e.message
    busy.value = false
  }
}
</script>

<template>
  <div class="modal-backdrop" @mousedown.self="close">
    <div class="pricing" role="dialog" aria-modal="true" aria-labelledby="pricing-title">
      <aside class="free">
        <div class="plan-name">Gratis <span class="tag">FREE</span></div>
        <div class="price">Rp 0</div>
        <ul>
          <li class="yes">{{ free.daily_downloads }}x Download per hari</li>
          <li class="yes">Maksimal Luas &lt; {{ maxArea }} m²</li>
          <li class="no">Download Sepuasnya</li>
          <li class="no">Luas Polygon Tanpa Batas</li>
        </ul>
        <div class="grow"></div>
        <div v-if="ui.pricingNote" class="note">⚠ {{ ui.pricingNote }}</div>
        <button class="btn btn--block current" disabled>
          {{ account.plan.premium ? 'Paket Gratis' : 'Paket Anda Saat Ini' }}
        </button>
      </aside>

      <section class="full">
        <button class="x" aria-label="Tutup" @click="close">✕</button>
        <h3 id="pricing-title">♛ Akses Penuh ✨</h3>
        <p class="lead">
          Upgrade ke <b>AKSES PENUH</b> untuk mendownload polygon sesuai standar OSS RBA dan Amdalnet tanpa batas!
        </p>
        <div class="feats">
          <div><b>Download Sepuasnya</b><small>Tidak ada batasan harian</small></div>
          <div><b>Luas Polygon Semaunya</b><small>Bebas gambar area luas</small></div>
          <div><b>Standar OSS RBA &amp; Amdalnet</b><small>Shapefile WGS 84 (EPSG:3857 / 4326)</small></div>
          <div><b>Semua Format</b><small>SHP, KML, GeoJSON, CSV koordinat</small></div>
        </div>

        <div v-if="account.plan.premium" class="alert alert--ok" style="margin-bottom: 10px">
          Akses Penuh Anda aktif sampai <b>{{ fmtDate(account.plan.premium_until) }}</b>. Membeli lagi akan menambah durasi.
        </div>

        <div class="sub">PILIH DURASI AKSES</div>
        <p v-if="loading" class="hint">Memuat paket…</p>
        <label v-for="p in plans" :key="p.code" class="opt" :class="{ on: pick === p.code }">
          <span v-if="p.popular" class="pop">POPULER 🔥</span>
          <input v-model="pick" type="radio" name="plan" :value="p.code" />
          <span class="grow">
            <b>{{ p.name }}</b>
            <small>{{ p.subtitle }}</small>
          </span>
          <b class="amt">{{ rupiah(p.price) }}</b>
        </label>

        <div class="methods">Metode Pembayaran: <span>QRIS</span> <span>Transfer Bank</span> <span>E-wallet</span> <span>Minimarket</span></div>
        <div v-if="err" class="alert alert--err" style="margin-bottom: 8px">{{ err }}</div>
        <div v-else-if="account.loaded && !account.paymentsEnabled && !loading" class="alert alert--warn" style="margin-bottom: 8px">
          Pembayaran online belum aktif. Hubungi admin GeoMap untuk aktivasi manual.
        </div>
        <button class="btn btn--primary btn--block buy" :disabled="busy || !pick || !account.paymentsEnabled" @click="buy">
          {{ busy ? 'Membuka halaman pembayaran…' : account.user ? 'BUKA AKSES PENUH' : 'DAFTAR / MASUK UNTUK MEMBELI' }}
        </button>
        <p class="foot">
          Pembayaran aman diproses melalui DOKU. Langganan tidak diperpanjang otomatis.<br />
          <RouterLink to="/syarat-ketentuan" @click="close">Syarat &amp; Ketentuan</RouterLink> •
          <RouterLink to="/kebijakan-privasi" @click="close">Kebijakan Privasi</RouterLink>
        </p>
      </section>
    </div>
  </div>
</template>

<style scoped>
.pricing { display: grid; grid-template-columns: 300px 1fr; width: min(940px, 100%); max-height: calc(100vh - 32px); overflow: auto; background: #fff; border-radius: 16px; box-shadow: 0 20px 60px rgb(0 0 0 / 25%); }
.free { background: #f6f8f7; padding: 24px; display: flex; flex-direction: column; border-radius: 16px 0 0 16px; }
.plan-name { font-size: 20px; font-weight: 700; color: var(--ink-2); display: flex; align-items: center; gap: 8px; }
.tag { font-size: 10px; background: #3b6fe0; color: #fff; padding: 2px 5px; border-radius: 4px; }
.price { font-size: 28px; font-weight: 800; margin: 4px 0 14px; }
.free ul { list-style: none; padding: 0; margin: 0; font-size: 14px; }
.free li { padding: 5px 0 5px 24px; position: relative; }
.free li::before { position: absolute; left: 0; }
.free li.yes::before { content: '✓'; color: var(--ink-2); }
.free li.no { color: #b3bdbb; }
.free li.no::before { content: '✕'; }
.note { background: var(--warn-soft); border: 1px solid #f3d899; color: #6b4800; border-radius: 10px; padding: 12px; font-size: 14px; margin: 16px 0 12px; }
.current { background: #e8ecea; color: var(--ink-3); border: 0; margin-top: 12px; }
.full { padding: 24px 28px; position: relative; }
.x { position: absolute; right: 16px; top: 14px; border: 0; background: none; font-size: 18px; color: var(--ink-3); cursor: pointer; }
.full h3 { font-size: 21px; margin-bottom: 4px; }
.lead { color: var(--ink-2); font-size: 14px; margin: 0 0 14px; }
.lead b { color: #3b6fe0; }
.feats { display: grid; grid-template-columns: 1fr 1fr; gap: 10px 20px; margin-bottom: 18px; }
.feats div { padding-left: 30px; position: relative; font-size: 14px; }
.feats div::before { content: '✓'; position: absolute; left: 0; top: 0; width: 22px; height: 22px; border-radius: 50%; background: #e8effd; color: #3b6fe0; display: flex; align-items: center; justify-content: center; font-size: 12px; }
.feats small { display: block; color: var(--ink-3); font-size: 12px; }
.sub { font-size: 12px; font-weight: 600; color: var(--ink-3); letter-spacing: 0.4px; margin-bottom: 8px; }
.opt { display: flex; align-items: center; gap: 12px; border: 1.5px solid var(--line); border-radius: 12px; padding: 14px 16px; margin-bottom: 10px; cursor: pointer; position: relative; }
.opt.on { border-color: #3b6fe0; background: #f3f7ff; box-shadow: 0 0 0 3px rgb(59 111 224 / 12%); }
.opt input { accent-color: #3b6fe0; width: 18px; height: 18px; }
.opt small { display: block; color: var(--ink-3); font-size: 12px; }
.amt { font-size: 16px; }
.pop { position: absolute; top: -10px; left: 20px; background: #f5a524; color: #fff; font-size: 10px; font-weight: 700; padding: 2px 8px; border-radius: 6px; }
.methods { text-align: center; font-size: 13px; color: var(--ink-2); margin: 8px 0 12px; }
.methods span { border: 1px solid var(--line); border-radius: 6px; padding: 1px 6px; margin-left: 4px; font-size: 12px; }
.buy { background: #3b6fe0; border-color: #3b6fe0; padding: 14px; font-size: 15px; font-weight: 700; letter-spacing: 0.3px; }
.buy:hover { background: #3262cc; border-color: #3262cc; }
.foot { text-align: center; font-size: 12px; color: var(--ink-3); margin: 10px 0 0; }
.foot a { color: var(--ink-3); }
@media (max-width: 760px) {
  .pricing { grid-template-columns: 1fr; }
  .free { border-radius: 16px 16px 0 0; order: 2; }
  .feats { grid-template-columns: 1fr; }
}
</style>
