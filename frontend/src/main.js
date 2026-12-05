import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import './style.css'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', component: () => import('./views/HomeView.vue'), meta: { title: 'Beranda' } },
    { path: '/digitasi', component: () => import('./views/DigitizeView.vue'), meta: { title: 'Digitasi Poligon', full: true } },
    { path: '/konverter', component: () => import('./views/ConvertView.vue'), meta: { title: 'Konverter KML ke SHP' } },
    { path: '/panduan', component: () => import('./views/GuideView.vue'), meta: { title: 'Panduan' } },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
  scrollBehavior: () => ({ top: 0 }),
})

router.afterEach((to) => {
  document.title = `${to.meta.title} — GeoMap KKPR`
})

createApp(App).use(router).mount('#app')
