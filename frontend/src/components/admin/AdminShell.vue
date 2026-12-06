<script setup>
// Kerangka dashboard admin: sidebar + header + konten (pola AdminShell pancar).
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { adminState, adminLogout, can, ROLE_LABEL, toast } from '../../lib/admin.js'

const route = useRoute()
const router = useRouter()
const open = ref(false)
watch(() => route.path, () => (open.value = false))

const groups = computed(() =>
  [
    { title: 'Ringkasan', items: [{ to: '/admin', label: 'Overview', icon: '◧', exact: true }] },
    {
      title: 'Pengguna',
      items: [
        { to: '/admin/pengguna', label: 'Pengguna', icon: '☺' },
        { to: '/admin/unduhan', label: 'Unduhan', icon: '⇩' },
      ],
    },
    {
      title: 'Keuangan',
      items: [
        { to: '/admin/order', label: 'Order & Pembayaran', icon: '₨' },
        { to: '/admin/akses', label: 'Riwayat Akses', icon: '⏱' },
        { to: '/admin/paket', label: 'Paket & Harga', icon: '▤' },
      ],
    },
    {
      title: 'Sistem',
      items: [
        { to: '/admin/pengaturan', label: 'Pengaturan', icon: '⚙' },
        can('superadmin') && { to: '/admin/admin', label: 'Akun Admin', icon: '⚿' },
        { to: '/admin/audit', label: 'Log Audit', icon: '☰' },
      ].filter(Boolean),
    },
  ],
)

function active(it) {
  return it.exact ? route.path === it.to : route.path === it.to || route.path.startsWith(it.to + '/')
}

async function out() {
  await adminLogout()
  router.push('/admin/login')
}
</script>

<template>
  <div class="adm">
    <aside class="adm-side" :class="{ open }">
      <RouterLink to="/admin" class="adm-brand">
        <img src="/favicon.svg" alt="" width="26" height="26" />
        <span>GeoMap <b>Admin</b></span>
      </RouterLink>
      <nav>
        <div v-for="g in groups" :key="g.title" class="adm-group">
          <div class="adm-group-title">{{ g.title }}</div>
          <RouterLink v-for="it in g.items" :key="it.to" :to="it.to" :class="{ on: active(it) }">
            <span class="ico">{{ it.icon }}</span>{{ it.label }}
          </RouterLink>
        </div>
      </nav>
      <div class="adm-side-foot">
        <a href="/" target="_blank" rel="noopener">↗ Buka situs</a>
      </div>
    </aside>
    <div v-if="open" class="adm-scrim" @click="open = false"></div>
    <div class="adm-main">
      <header class="adm-top">
        <button class="adm-burger" aria-label="Menu" @click="open = !open">☰</button>
        <h1>{{ route.meta.title }}</h1>
        <div class="grow"></div>
        <RouterLink to="/admin/profil" class="adm-me">
          <span class="adm-role" :data-role="adminState.admin?.role">{{ ROLE_LABEL[adminState.admin?.role] }}</span>
          {{ adminState.admin?.name || adminState.admin?.email }}
        </RouterLink>
        <button class="btn btn--sm" @click="out">Keluar</button>
      </header>
      <div class="adm-content">
        <RouterView />
      </div>
    </div>
    <div v-if="toast" class="adm-toast" :class="'alert alert--' + toast.kind">{{ toast.msg }}</div>
  </div>
</template>

<style>
.adm { display: flex; min-height: 100vh; background: var(--bg); }
.adm-side { width: 232px; flex: none; background: #0c2f28; color: #cfe3de; display: flex; flex-direction: column; position: sticky; top: 0; height: 100vh; }
.adm-brand { display: flex; align-items: center; gap: 10px; padding: 16px 18px; color: #fff; text-decoration: none; font-size: 16px; border-bottom: 1px solid rgb(255 255 255 / 8%); }
.adm-brand b { color: var(--accent); }
.adm-side nav { flex: 1; overflow: auto; padding: 8px 10px; }
.adm-group { margin-top: 10px; }
.adm-group-title { font-size: 10.5px; text-transform: uppercase; letter-spacing: 0.8px; color: #7fa79d; padding: 4px 10px; font-weight: 700; }
.adm-side nav a { display: flex; align-items: center; gap: 10px; padding: 7px 10px; border-radius: 7px; color: #cfe3de; text-decoration: none; font-size: 14px; }
.adm-side nav a:hover { background: rgb(255 255 255 / 6%); color: #fff; }
.adm-side nav a.on { background: rgb(245 180 60 / 16%); color: #fff; font-weight: 600; }
.adm-side nav a .ico { width: 18px; text-align: center; opacity: 0.85; }
.adm-side-foot { padding: 12px 18px; border-top: 1px solid rgb(255 255 255 / 8%); font-size: 13px; }
.adm-side-foot a { color: #9cc4ba; text-decoration: none; }
.adm-main { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.adm-top { height: 56px; display: flex; align-items: center; gap: 12px; padding: 0 24px; background: #fff; border-bottom: 1px solid var(--line); position: sticky; top: 0; z-index: 10; }
.adm-top h1 { font-size: 18px; margin: 0; }
.adm-burger { display: none; border: 0; background: none; font-size: 20px; cursor: pointer; }
.adm-me { display: inline-flex; align-items: center; gap: 8px; color: var(--ink-2); text-decoration: none; font-size: 13.5px; max-width: 260px; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.adm-role { font-size: 10.5px; font-weight: 800; text-transform: uppercase; letter-spacing: 0.4px; padding: 2px 7px; border-radius: 5px; background: var(--brand-soft); color: var(--brand); }
.adm-role[data-role='superadmin'] { background: #fde9c4; color: #7a4d00; }
.adm-role[data-role='finance'] { background: #e5ecfb; color: #2f4f99; }
.adm-content { padding: 24px; max-width: 1320px; width: 100%; }
.adm-scrim { display: none; }
.adm-toast { position: fixed; right: 20px; bottom: 20px; z-index: 3000; box-shadow: var(--shadow); min-width: 240px; }

/* elemen bersama halaman admin */
.adm-cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 12px; margin-bottom: 16px; }
.adm-stat { padding: 14px 16px; }
.adm-stat .k { font-size: 12px; color: var(--ink-3); font-weight: 600; text-transform: uppercase; letter-spacing: 0.4px; }
.adm-stat .v { font-size: 24px; font-weight: 700; margin-top: 2px; }
.adm-stat .s { font-size: 12.5px; color: var(--ink-3); }
.adm-panel { padding: 16px; margin-bottom: 16px; }
.adm-panel > h3 { font-size: 15px; margin-bottom: 12px; display: flex; align-items: center; gap: 8px; }
.adm-filters { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 12px; align-items: center; }
.adm-filters .input { width: auto; min-width: 160px; }
.adm-filters .input.q { flex: 1; min-width: 220px; max-width: 420px; }
.adm-table-wrap { overflow-x: auto; }
.adm-table { width: 100%; border-collapse: collapse; font-size: 13.5px; }
.adm-table th { text-align: left; font-size: 11.5px; text-transform: uppercase; letter-spacing: 0.4px; color: var(--ink-3); font-weight: 700; padding: 8px 10px; border-bottom: 1px solid var(--line); white-space: nowrap; background: #fafcfb; }
.adm-table td { padding: 9px 10px; border-bottom: 1px solid #eef2f1; vertical-align: top; }
.adm-table tr.click { cursor: pointer; }
.adm-table tr.click:hover td { background: #f6faf9; }
.adm-table .r { text-align: right; white-space: nowrap; }
.adm-table .nw { white-space: nowrap; }
.adm-table .muted, .muted { color: var(--ink-3); }
.adm-table .empty { text-align: center; color: var(--ink-3); padding: 28px; }
.adm-pager { display: flex; align-items: center; gap: 8px; justify-content: flex-end; margin-top: 10px; font-size: 13px; color: var(--ink-3); }
.adm-grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; }
.adm-kv { display: grid; grid-template-columns: 150px 1fr; gap: 6px 12px; font-size: 14px; }
.adm-kv dt { color: var(--ink-3); }
.adm-kv dd { margin: 0; }
.badge--muted { background: #eef2f1; color: var(--ink-2); }
.badge--blue { background: #e5ecfb; color: #2f4f99; }
.json { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: 12px; color: var(--ink-2); white-space: pre-wrap; word-break: break-word; max-width: 520px; }

@media (max-width: 900px) {
  .adm-side { position: fixed; left: 0; top: 0; z-index: 50; transform: translateX(-100%); transition: transform 0.2s; }
  .adm-side.open { transform: none; }
  .adm-scrim { display: block; position: fixed; inset: 0; background: rgb(0 0 0 / 35%); z-index: 40; }
  .adm-burger { display: block; }
  .adm-content { padding: 16px; }
  .adm-grid2 { grid-template-columns: 1fr; }
  .adm-me { display: none; }
}
</style>
