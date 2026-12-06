<script setup>
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { adminLogin } from '../../lib/admin.js'

const route = useRoute()
const router = useRouter()
const email = ref('')
const password = ref('')
const busy = ref(false)
const error = ref('')

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await adminLogin(email.value, password.value)
    const next = typeof route.query.next === 'string' && route.query.next.startsWith('/admin') ? route.query.next : '/admin'
    router.replace(next)
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="adm-login">
    <form class="card" @submit.prevent="submit">
      <div class="adm-login-head">
        <img src="/favicon.svg" alt="" width="34" height="34" />
        <div>
          <h2>GeoMap Admin</h2>
          <p class="hint">Khusus pengelola tools.geomap.web.id</p>
        </div>
      </div>
      <label class="label" for="ae">Email admin</label>
      <input id="ae" v-model="email" class="input" type="email" autocomplete="username" required autofocus />
      <label class="label" for="ap">Password</label>
      <input id="ap" v-model="password" class="input" type="password" autocomplete="current-password" required />
      <div v-if="error" class="alert alert--err" style="margin-top: 12px">{{ error }}</div>
      <button class="btn btn--primary btn--block" style="margin-top: 16px" :disabled="busy">{{ busy ? 'Memeriksa…' : 'Masuk' }}</button>
      <p class="hint" style="margin-top: 14px">
        Belum punya akun admin? Buat di server: <code>make admin EMAIL=… PASSWORD=…</code>
      </p>
    </form>
  </div>
</template>

<style>
.adm-login { min-height: 100vh; display: flex; align-items: center; justify-content: center; padding: 20px; background: linear-gradient(160deg, #0c2f28, #145c4d); }
.adm-login form { width: min(400px, 100%); padding: 28px; }
.adm-login-head { display: flex; gap: 12px; align-items: center; margin-bottom: 8px; }
.adm-login-head h2 { margin: 0; font-size: 20px; }
.adm-login-head .hint { margin: 0; }
</style>
