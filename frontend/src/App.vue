<script setup>
import { ref, watch } from 'vue'
import { useRoute } from 'vue-router'

const route = useRoute()
const open = ref(false)
watch(() => route.path, () => (open.value = false))
</script>

<template>
  <div class="app" :class="{ 'app--full': route.meta.full }">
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
      </nav>
    </header>
    <main class="main">
      <RouterView />
    </main>
  </div>
</template>
