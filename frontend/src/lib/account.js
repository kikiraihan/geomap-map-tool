// State akun & paket (gratis / Akses Penuh) + dialog global (masuk, harga, disclaimer).
import { reactive } from 'vue'
import * as api from './api.js'

export const DISCLAIMER_KEY = 'geomap-disclaimer-v1'

/** Tampilkan disclaimer bila belum pernah disetujui di browser ini. */
export function showDisclaimerOnce() {
  try {
    if (localStorage.getItem(DISCLAIMER_KEY)) return
  } catch {
    /* abaikan */
  }
  ui.disclaimer = true
}

export const account = reactive({
  loaded: false,
  accounts: true, // false = server tanpa database (mode pengembangan, tanpa batas)
  user: null, // { id, email, name }
  plan: { premium: false, premium_until: null },
  usage: null, // { downloads_today, downloads_left }
  free: { daily_downloads: 1, max_area_m2: 100 },
  paymentsEnabled: false,
  config: null, // /api/config: parcels, contact_email, ...
})

export const ui = reactive({
  auth: null, // null | 'login' | 'register'
  pricing: false,
  pricingNote: '', // pesan alasan (mis. luas melebihi batas gratis)
  disclaimer: false,
  afterLogin: null, // fungsi yang dijalankan setelah berhasil masuk (mis. ulangi unduhan)
})

function apply(me) {
  account.user = me.user || null
  account.plan = me.plan || { premium: false }
  account.usage = me.usage || null
  if (me.free) account.free = me.free
  account.paymentsEnabled = !!me.payments_enabled
}

export async function loadAccount() {
  try {
    const cfg = await api.getConfig()
    account.config = cfg
    account.accounts = cfg.accounts !== false
    if (cfg.free) account.free = cfg.free
    if (account.accounts) apply(await api.getMe())
  } catch {
    /* server lama / offline: biarkan default */
  } finally {
    account.loaded = true
  }
}

export async function refreshMe() {
  if (account.accounts) apply(await api.getMe())
}

export async function login(email, password) {
  apply(await api.login(email, password))
  runAfterLogin()
}

export async function register(email, password, name) {
  apply(await api.register(email, password, name))
  runAfterLogin()
}

function runAfterLogin() {
  ui.auth = null
  const fn = ui.afterLogin
  ui.afterLogin = null
  if (fn) setTimeout(fn, 0)
}

export async function logout() {
  await api.logout()
  account.user = null
  account.plan = { premium: false }
  account.usage = null
}

export function openPricing(note = '') {
  ui.pricingNote = note
  ui.pricing = true
}

export function openAuth(mode = 'login', afterLogin = null) {
  ui.afterLogin = afterLogin
  ui.auth = mode
}

/**
 * Tangani error unduhan dari server: 401 → dialog masuk, 402 → dialog Akses Penuh.
 * Mengembalikan true bila error sudah ditangani (tidak perlu ditampilkan sebagai error biasa).
 * retry: fungsi untuk mengulang unduhan setelah pengguna masuk.
 */
export function handleGateError(err, retry) {
  if (err?.code === 'login_required') {
    openAuth('register', retry)
    return true
  }
  if (err?.code === 'upgrade_required') {
    refreshMe().catch(() => {})
    openPricing(err.message)
    return true
  }
  return false
}

export const rupiah = (n) => 'Rp ' + Number(n || 0).toLocaleString('id-ID')

export function fmtDate(s) {
  if (!s) return '-'
  return new Date(s).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' })
}
