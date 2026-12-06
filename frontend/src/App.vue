<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import AuthDialog from './components/AuthDialog.vue'
import PricingDialog from './components/PricingDialog.vue'
import DisclaimerDialog from './components/DisclaimerDialog.vue'
import { account, ui, loadAccount, openAuth, openPricing } from './lib/account.js'

const route = useRoute()
const open = ref(false)
watch(() => route.path, () => (open.value = false))
onMounted(loadAccount)

// Dashboard admin punya tata letak sendiri (AdminShell), tanpa topbar & dialog situs publik.
const isAdmin = computed(() => route.meta.admin || route.meta.adminGuest || route.path.startsWith('/admin'))
const announcement = computed(() => account.config?.announcement || '')
const hideAnn = ref(sessionStorage.getItem('geomap-ann-hide') || '')
function closeAnn() {
  hideAnn.value = announcement.value
  sessionStorage.setItem('geomap-ann-hide', announcement.value)
}
</script>

<template>
  <RouterView v-if="isAdmin" />
  <div v-else class="app" :class="{ 'app--full': route.meta.full }">
    <div v-if="announcement && hideAnn !== announcement" class="announce" role="status">
      <span>📢 {{ announcement }}</span>
      <button aria-label="Tutup pengumuman" @click="closeAnn">✕</button>
    </div>
    <header class="topbar">
      <RouterLink to="/" class="brand">
        <img src="/favicon.svg" alt="" width="28" height="28" />
        <span>GeoMap <b>KKPR</b></span>
      </RouterLink>
      <button class="menu-btn" aria-label="Menu" @click="open = !open">☰</button>
      <nav :class="{ open }">
        <RouterLink to="/digitasi">Digitasi Poligon</RouterLink>
        <RouterLink to="/konverter">Konverter KML → SHP</RouterLink>
        <RouterLink to="/panduan">Panduan OSS</RouterLink>
        <template v-if="account.loaded && account.accounts">
          <button v-if="!account.plan.premium" class="nav-cta" @click="openPricing()">⚡ Akses Penuh</button>
          <RouterLink v-if="account.user" to="/akun" class="nav-user">
            <span class="plan-pill" :class="{ premium: account.plan.premium }">{{ account.plan.premium ? 'PENUH' : 'GRATIS' }}</span>
            {{ account.user.name || account.user.email }}
          </RouterLink>
          <a v-else href="#" @click.prevent="openAuth('login')">Masuk</a>
        </template>
      </nav>
    </header>
    <main class="main">
      <RouterView />
    </main>
    <AuthDialog v-if="ui.auth" />
    <PricingDialog v-if="ui.pricing" />
    <DisclaimerDialog v-if="ui.disclaimer" />
  </div>
</template>

<style>
.topbar nav { align-items: center; }
.nav-cta { border: 0; background: var(--accent); color: #3a2600; font: inherit; font-weight: 700; font-size: 13.5px; padding: 7px 12px; border-radius: 8px; cursor: pointer; margin-left: 6px; }
.nav-cta:hover { background: #f8c25e; }
.topbar nav a.nav-user { display: inline-flex; align-items: center; gap: 6px; max-width: 220px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.plan-pill { font-size: 10px; font-weight: 800; letter-spacing: 0.4px; padding: 1px 6px; border-radius: 5px; background: rgb(255 255 255 / 18%); color: #fff; }
.plan-pill.premium { background: var(--accent); color: #3a2600; }
.announce { flex: none; display: flex; align-items: center; justify-content: center; gap: 12px; background: var(--accent); color: #3a2600; font-size: 13.5px; font-weight: 600; padding: 6px 40px 6px 16px; position: relative; text-align: center; }
.announce button { position: absolute; right: 10px; border: 0; background: none; cursor: pointer; font-size: 14px; color: #3a2600; }
@media (max-width: 760px) {
  .topbar nav.open { align-items: stretch; }
  .nav-cta { margin: 4px 0; }
}
</style>
