<script setup>
// Penafian (disclaimer) batas persil. Tampil sekali saat pertama membuka Digitasi, dan setiap
// kali dibuka dari tombol ⓘ di peta. Sumber & kontak dari /api/config (PARCEL_SOURCE_LINK, CONTACT_EMAIL).
import { computed } from 'vue'
import { account, ui, DISCLAIMER_KEY } from '../lib/account.js'

const link = computed(() => account.config?.parcels?.link || 'https://bhumi.atrbpn.go.id')
const email = computed(() => account.config?.contact_email || '')

function ok() {
  try {
    localStorage.setItem(DISCLAIMER_KEY, '1')
  } catch {
    /* abaikan */
  }
  ui.disclaimer = false
}
</script>

<template>
  <div class="modal-backdrop" @mousedown.self="ok">
    <div class="disc" role="dialog" aria-modal="true" aria-labelledby="disc-title">
      <div class="icon">i</div>
      <h3 id="disc-title">Penafian (Disclaimer)</h3>
      <p class="sub">Batas persil pertanahan yang ditampilkan memiliki keterbatasan berikut:</p>
      <ol>
        <li>
          Data batas persil dihimpun dan diolah dari informasi publik yang beredar di internet, terutama
          <a :href="link" target="_blank" rel="noopener">{{ link }}</a>.
        </li>
        <li>Data ini disajikan semata-mata untuk bantuan visual dan bukan merupakan referensi legal.</li>
        <li>Data ini disajikan apa adanya dan kami tidak menjamin kelengkapan, keakuratan, dan kebenarannya.</li>
        <li v-if="email">Informasi lebih lanjut dapat melalui email <a :href="`mailto:${email}`">{{ email }}</a>.</li>
        <li v-else>Informasi lebih lanjut dapat melalui <a href="https://geomap.web.id" target="_blank" rel="noopener">geomap.web.id</a>.</li>
      </ol>
      <button class="btn btn--block mengerti" @click="ok">Mengerti</button>
    </div>
  </div>
</template>

<style scoped>
.disc { background: #fff; border-radius: 16px; width: min(420px, 100%); padding: 24px; text-align: center; box-shadow: 0 20px 60px rgb(0 0 0 / 25%); max-height: calc(100vh - 32px); overflow: auto; }
.icon { width: 52px; height: 52px; border-radius: 50%; background: #fdf3df; color: #d89a1c; margin: 0 auto 12px; display: flex; align-items: center; justify-content: center; font-weight: 700; font-size: 20px; font-family: Georgia, serif; box-shadow: inset 0 0 0 2px #e9b44c; }
h3 { font-size: 19px; margin-bottom: 6px; }
.sub { color: var(--ink-2); font-size: 14px; margin: 0 0 14px; }
ol { text-align: left; background: #f6f8f7; border-radius: 12px; padding: 14px 16px 14px 34px; margin: 0 0 18px; font-size: 14px; color: var(--ink-2); }
ol li + li { margin-top: 10px; }
ol a { overflow-wrap: anywhere; }
.mengerti { background: #17211f; color: #fff; border-color: #17211f; padding: 12px; font-weight: 600; border-radius: 10px; }
.mengerti:hover { background: #2a3734; border-color: #2a3734; }
</style>
