<script setup>
// Dialog masuk / daftar akun (email + password). Akun gratis dibutuhkan untuk mengunduh.
import { computed, ref } from 'vue'
import { account, ui, login, register } from '../lib/account.js'

const email = ref('')
const password = ref('')
const name = ref('')
const busy = ref(false)
const err = ref('')
const isRegister = computed(() => ui.auth === 'register')

async function submit() {
  busy.value = true
  err.value = ''
  try {
    if (isRegister.value) await register(email.value, password.value, name.value)
    else await login(email.value, password.value)
  } catch (e) {
    err.value = e.message
  } finally {
    busy.value = false
  }
}

function close() {
  ui.auth = null
  ui.afterLogin = null
}
</script>

<template>
  <div class="modal-backdrop" @mousedown.self="close">
    <form class="modal auth" role="dialog" aria-modal="true" @submit.prevent="submit">
      <header>
        <h3>{{ isRegister ? 'Daftar akun gratis' : 'Masuk' }}</h3>
        <button type="button" class="btn btn--ghost btn--sm" style="margin-left: auto" @click="close">✕</button>
      </header>
      <div class="body">
        <p class="hint" style="margin: 0 0 6px">
          {{ isRegister
            ? `Akun gratis: ${account.free.daily_downloads}x download per hari, luas polygon < ${account.free.max_area_m2} m². Upgrade kapan saja ke Akses Penuh.`
            : 'Masuk untuk mengunduh polygon dan melihat paket Anda.' }}
        </p>
        <template v-if="isRegister">
          <label class="label" for="au-name">Nama (opsional)</label>
          <input id="au-name" v-model="name" class="input" autocomplete="name" maxlength="80" />
        </template>
        <label class="label" for="au-email">Email</label>
        <input id="au-email" v-model="email" class="input" type="email" autocomplete="email" required />
        <label class="label" for="au-pass">Password</label>
        <input
          id="au-pass"
          v-model="password"
          class="input"
          type="password"
          :autocomplete="isRegister ? 'new-password' : 'current-password'"
          minlength="8"
          required
        />
        <p v-if="isRegister" class="hint">Minimal 8 karakter.</p>
        <div v-if="err" class="alert alert--err" style="margin-top: 10px">{{ err }}</div>
        <p class="switch">
          <template v-if="isRegister">Sudah punya akun? <a href="#" @click.prevent="ui.auth = 'login'">Masuk</a></template>
          <template v-else>Belum punya akun? <a href="#" @click.prevent="ui.auth = 'register'">Daftar gratis</a></template>
        </p>
      </div>
      <footer>
        <button type="button" class="btn" @click="close">Batal</button>
        <button class="btn btn--primary" :disabled="busy">{{ busy ? '…' : isRegister ? 'Daftar' : 'Masuk' }}</button>
      </footer>
    </form>
  </div>
</template>

<style scoped>
.auth { width: min(420px, 100%); }
.switch { font-size: 13.5px; margin: 14px 0 0; color: var(--ink-2); }
</style>
