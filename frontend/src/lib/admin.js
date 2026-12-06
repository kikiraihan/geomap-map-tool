// Dashboard admin: klien API /api/admin/* + status login admin (terpisah dari akun pengguna).
import { reactive, ref, watch } from 'vue'

const BASE = import.meta.env?.VITE_API_BASE || ''

export const adminState = reactive({
  checked: false,
  admin: null, // { id, email, name, role }
})

export const ROLE_RANK = { support: 1, finance: 2, superadmin: 3 }
export const ROLE_LABEL = { support: 'Support', finance: 'Keuangan', superadmin: 'Superadmin' }

/** Peran admin saat ini minimal `role`? */
export function can(role) {
  return !!adminState.admin && ROLE_RANK[adminState.admin.role] >= ROLE_RANK[role]
}

export async function adminApi(method, path, body) {
  const opt = { method, headers: {}, credentials: 'same-origin' }
  if (body !== undefined) {
    opt.headers['Content-Type'] = 'application/json'
    opt.body = JSON.stringify(body)
  }
  const res = await fetch(`${BASE}/api/admin${path}`, opt)
  let data = null
  try {
    data = await res.json()
  } catch {
    /* bukan JSON */
  }
  if (!res.ok) {
    const err = new Error(data?.error || `HTTP ${res.status}`)
    err.status = res.status
    err.code = data?.code
    if (res.status === 401 && !path.startsWith('/auth/login')) {
      adminState.admin = null
      onUnauthorized?.()
    }
    throw err
  }
  return data
}

let onUnauthorized = null
export function setUnauthorizedHandler(fn) {
  onUnauthorized = fn
}

export async function checkAdmin() {
  if (adminState.checked) return adminState.admin
  try {
    const r = await adminApi('GET', '/auth/me')
    adminState.admin = r.admin
  } catch {
    adminState.admin = null
  } finally {
    adminState.checked = true
  }
  return adminState.admin
}

export async function adminLogin(email, password) {
  const r = await adminApi('POST', '/auth/login', { email, password })
  adminState.admin = r.admin
  adminState.checked = true
  return r.admin
}

export async function adminLogout() {
  try {
    await adminApi('POST', '/auth/logout')
  } finally {
    adminState.admin = null
  }
}

/**
 * Daftar berhalaman dengan filter. `filters` = reactive object; perubahan filter → halaman 1.
 * Mengembalikan { rows, total, page, pages, loading, error, extra, load }.
 */
export function useList(path, filters) {
  const st = reactive({ rows: [], total: 0, page: 1, pages: 1, perPage: 50, loading: false, error: '', extra: {} })
  let seq = 0
  async function load(page = st.page) {
    const my = ++seq
    st.loading = true
    st.error = ''
    const q = new URLSearchParams()
    for (const [k, v] of Object.entries(filters || {})) if (v !== '' && v != null) q.set(k, v)
    q.set('page', page)
    try {
      const r = await adminApi('GET', `${path}?${q}`)
      if (my !== seq) return
      const { data, total, page: p, per_page, ...extra } = r
      Object.assign(st, { rows: data, total, page: p, perPage: per_page, pages: Math.max(1, Math.ceil(total / per_page)), extra })
    } catch (e) {
      if (my === seq) st.error = e.message
    } finally {
      if (my === seq) st.loading = false
    }
  }
  let timer = null
  if (filters) {
    watch(
      () => ({ ...filters }),
      () => {
        clearTimeout(timer)
        timer = setTimeout(() => load(1), 250)
      },
    )
  }
  st.load = load
  return st
}

/** Notifikasi singkat (toast) di dashboard. */
export const toast = ref(null)
let toastTimer = null
export function notify(msg, kind = 'ok') {
  toast.value = { msg, kind }
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => (toast.value = null), 3500)
}

export const num = (n) => Number(n || 0).toLocaleString('id-ID')

export function fmtDay(s) {
  if (!s) return '-'
  return new Date(s).toLocaleDateString('id-ID', { day: 'numeric', month: 'short' })
}

/** "3 jam lalu", "2 hari lagi". */
export function relTime(s) {
  if (!s) return '-'
  const diff = (new Date(s).getTime() - Date.now()) / 1000
  const abs = Math.abs(diff)
  const rtf = new Intl.RelativeTimeFormat('id', { numeric: 'auto' })
  if (abs < 60) return rtf.format(Math.round(diff), 'second')
  if (abs < 3600) return rtf.format(Math.round(diff / 60), 'minute')
  if (abs < 86400) return rtf.format(Math.round(diff / 3600), 'hour')
  return rtf.format(Math.round(diff / 86400), 'day')
}

export function hoursLabel(h) {
  const a = Math.abs(h)
  const sign = h < 0 ? '−' : ''
  if (a % 24 === 0 && a >= 24) return `${sign}${a / 24} hari`
  return `${sign}${a} jam`
}

export const ORDER_STATUS = {
  pending: ['Menunggu', 'warn'],
  paid: ['Lunas', 'ok'],
  expired: ['Kedaluwarsa', ''],
  failed: ['Gagal', 'err'],
}

export const GRANT_SOURCE = { order: 'Pembayaran', manual: 'Manual', adjust: 'Diubah admin' }

export const ACTION_LABEL = {
  'admin.login': 'Admin masuk',
  'admin.login_failed': 'Login admin gagal',
  'admin.password_changed': 'Ganti password sendiri',
  'admin.created': 'Admin dibuat',
  'admin.updated': 'Admin diubah',
  'user.updated': 'Data pengguna diubah',
  'user.disabled': 'Pengguna diblokir',
  'user.enabled': 'Blokir dibuka',
  'user.sessions_revoked': 'Paksa keluar',
  'user.password_reset': 'Reset password',
  'user.access_granted': 'Beri akses penuh',
  'user.access_set': 'Atur akhir akses',
  'user.access_revoked': 'Cabut akses',
  'order.checked': 'Cek status DOKU',
  'plan.created': 'Paket dibuat',
  'plan.updated': 'Paket diubah',
  'settings.updated': 'Pengaturan diubah',
}
