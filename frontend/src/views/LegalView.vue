<script setup>
// Syarat & Ketentuan dan Kebijakan Privasi (ringkas). TINJAU ULANG isinya sebelum produksi —
// biasanya diminta DOKU saat aktivasi merchant.
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { account } from '../lib/account.js'

const route = useRoute()
const privacy = computed(() => route.path === '/kebijakan-privasi')
const contact = computed(() => account.config?.contact_email)
</script>

<template>
  <div class="page legal">
    <template v-if="!privacy">
      <h1>Syarat &amp; Ketentuan</h1>
      <ol>
        <li>GeoMap Tools membantu membuat file poligon (Shapefile, KML, GeoJSON, CSV) untuk keperluan seperti unggah KKPR di OSS RBA. Keabsahan isi berkas tetap menjadi tanggung jawab pengguna.</li>
        <li><b>Paket Gratis</b>: {{ account.free.daily_downloads }}x download poligon per hari (tanggal WIB) dengan luas total &lt; {{ account.free.max_area_m2 }} m². Mengunduh poligon yang sama dalam format lain di hari yang sama tidak menambah hitungan.</li>
        <li><b>Akses Penuh</b>: download tanpa batas harian dan tanpa batas luas selama masa aktif paket (Harian 24 jam, Mingguan 7 hari, Bulanan 28 hari) sejak pembayaran dikonfirmasi. Membeli lagi menambah durasi dari akhir masa aktif.</li>
        <li>Pembayaran diproses oleh DOKU. Paket <b>tidak diperpanjang otomatis</b>. Pembayaran yang sudah berhasil tidak dapat dikembalikan kecuali terjadi kesalahan sistem dari pihak kami.</li>
        <li>Batas persil dan peta dasar dari pihak ketiga hanya bantuan visual, bukan referensi legal (lihat Penafian di halaman Digitasi).</li>
        <li>Dilarang menyalahgunakan layanan (otomatisasi berlebihan, berbagi akun, mencoba menembus batas paket). Akun yang melanggar dapat dinonaktifkan.</li>
      </ol>
    </template>
    <template v-else>
      <h1>Kebijakan Privasi</h1>
      <ol>
        <li>Data akun yang kami simpan: email, nama (opsional), password dalam bentuk hash, dan riwayat pembayaran.</li>
        <li>Untuk menerapkan batas paket kami mencatat setiap unduhan: waktu, alamat IP, format, luas, jumlah poligon, dan sidik jari (hash) geometri. <b>Koordinat poligon Anda tidak disimpan</b> di server.</li>
        <li>Pekerjaan digitasi tersimpan di browser Anda sendiri (localStorage).</li>
        <li>Data pembayaran (kartu, rekening, e-wallet) diproses langsung oleh DOKU dan tidak melewati server kami.</li>
        <li>Kami tidak menjual data pribadi. Data dapat dihapus atas permintaan pengguna.</li>
      </ol>
    </template>
    <p class="hint">
      Pertanyaan:
      <a v-if="contact" :href="`mailto:${contact}`">{{ contact }}</a>
      <a v-else href="https://geomap.web.id" target="_blank" rel="noopener">geomap.web.id</a>
    </p>
  </div>
</template>

<style scoped>
.legal { max-width: 760px; }
.legal li + li { margin-top: 10px; }
</style>
