import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import './style.css'
import { checkAdmin, setUnauthorizedHandler } from './lib/admin.js'

// Dashboard admin (/admin/*): akun admin terpisah dari akun pengguna, pola sama dengan pancar.
const adminChildren = [
  ['', 'Overview', () => import('./views/admin/AdminOverview.vue')],
  ['pengguna', 'Pengguna', () => import('./views/admin/AdminUsers.vue')],
  ['pengguna/:id', 'Detail Pengguna', () => import('./views/admin/AdminUserDetail.vue')],
  ['unduhan', 'Unduhan', () => import('./views/admin/AdminDownloads.vue')],
  ['order', 'Order & Pembayaran', () => import('./views/admin/AdminOrders.vue')],
  ['akses', 'Riwayat Akses', () => import('./views/admin/AdminGrants.vue')],
  ['paket', 'Paket & Harga', () => import('./views/admin/AdminPlans.vue')],
  ['pengaturan', 'Pengaturan', () => import('./views/admin/AdminSettings.vue')],
  ['admin', 'Akun Admin', () => import('./views/admin/AdminAdmins.vue'), 'superadmin'],
  ['audit', 'Log Audit', () => import('./views/admin/AdminAudit.vue')],
  ['profil', 'Profil', () => import('./views/admin/AdminProfile.vue')],
].map(([path, title, component, role]) => ({ path, component, meta: { title, admin: true, role } }))

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', component: () => import('./views/HomeView.vue'), meta: { title: 'Beranda' } },
    { path: '/digitasi', component: () => import('./views/DigitizeView.vue'), meta: { title: 'Digitasi Poligon', full: true } },
    { path: '/konverter', component: () => import('./views/ConvertView.vue'), meta: { title: 'Konverter KML ke SHP' } },
    { path: '/panduan', component: () => import('./views/GuideView.vue'), meta: { title: 'Panduan' } },
    { path: '/akun', component: () => import('./views/AccountView.vue'), meta: { title: 'Akun Saya' } },
    { path: '/syarat-ketentuan', component: () => import('./views/LegalView.vue'), meta: { title: 'Syarat & Ketentuan' } },
    { path: '/kebijakan-privasi', component: () => import('./views/LegalView.vue'), meta: { title: 'Kebijakan Privasi' } },
    { path: '/admin/login', component: () => import('./views/admin/AdminLogin.vue'), meta: { title: 'Masuk Admin', adminGuest: true } },
    { path: '/admin', component: () => import('./components/admin/AdminShell.vue'), meta: { title: 'Admin', admin: true }, children: adminChildren },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
  scrollBehavior: () => ({ top: 0 }),
})

// Guard admin: belum login → /admin/login?next=…; sudah login → jangan tampilkan halaman login.
router.beforeEach(async (to) => {
  if (!to.meta.admin && !to.meta.adminGuest) return true
  const admin = await checkAdmin()
  if (to.meta.adminGuest) return admin ? '/admin' : true
  if (!admin) return { path: '/admin/login', query: to.fullPath !== '/admin' ? { next: to.fullPath } : {} }
  if (to.meta.role === 'superadmin' && admin.role !== 'superadmin') return '/admin'
  return true
})
setUnauthorizedHandler(() => {
  const cur = router.currentRoute.value
  if (cur.meta.admin) router.replace({ path: '/admin/login', query: { next: cur.fullPath } })
})

router.afterEach((to) => {
  const isAdmin = to.meta.admin || to.meta.adminGuest
  document.title = `${to.meta.title} — ${isAdmin ? 'GeoMap Admin' : 'GeoMap KKPR'}`
  // Halaman admin tidak untuk mesin pencari.
  let robots = document.querySelector('meta[name="robots"][data-admin]')
  if (isAdmin && !robots) {
    robots = Object.assign(document.createElement('meta'), { name: 'robots', content: 'noindex, nofollow' })
    robots.dataset.admin = '1'
    document.head.appendChild(robots)
  } else if (!isAdmin && robots) robots.remove()
})

createApp(App).use(router).mount('#app')
