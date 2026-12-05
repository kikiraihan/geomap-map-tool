<template>
  <div>
    <section class="hero">
      <div class="hero-inner">
        <span class="pill">Gratis · Tanpa instal aplikasi GIS</span>
        <h1>Buat Shapefile Polygon untuk <span>KKPR di OSS RBA</span> dalam hitungan menit</h1>
        <p>
          Gambar batas lokasi usaha langsung di atas citra satelit, atau masukkan koordinat. Unduh file
          <b>.zip</b> berisi Shapefile dengan sistem koordinat <b>WGS 84</b> dan proyeksi
          <b>Mercator Auxiliary Sphere</b> — siap diunggah pada kolom <i>Unggah Polygon Posisi Lokasi</i>.
        </p>
        <div class="row cta">
          <RouterLink to="/digitasi" class="btn btn--accent btn--lg">Mulai Digitasi →</RouterLink>
          <RouterLink to="/konverter" class="btn btn--lg ghost">Konversi KML ke SHP</RouterLink>
        </div>
      </div>
    </section>

    <section class="page">
      <h2>Cara kerja</h2>
      <ol class="steps">
        <li><b>Cari lokasi</b><span>Ketik alamat/nama tempat, koordinat, atau gunakan GPS.</span></li>
        <li><b>Buat poligon</b><span>Klik sudut-sudut lahan di peta satelit, input koordinat (desimal, DMS, UTM), atau impor KML/KMZ/GeoJSON.</span></li>
        <li><b>Periksa</b><span>Lihat luas (m² & ha), edit titik, lalu validasi otomatis sesuai aturan KKPR.</span></li>
        <li><b>Unduh .zip</b><span>Shapefile lengkap (.shp .shx .dbf .prj .cpg) langsung siap unggah.</span></li>
      </ol>

      <h2>Fitur</h2>
      <div class="features">
        <div class="card"><h3>🛰️ Peta satelit gratis</h3><p>Citra Esri World Imagery, OpenStreetMap, Carto, dan OpenTopoMap — beralih kapan saja.</p></div>
        <div class="card"><h3>📐 Standar KKPR</h3><p>WGS 84 / Mercator Auxiliary Sphere (EPSG:3857), ring tertutup, orientasi standar ESRI, bebas self-intersection.</p></div>
        <div class="card"><h3>⌨️ Input koordinat fleksibel</h3><p>Desimal, derajat-menit-detik (LS/BT), UTM zona 46–54, atau paste langsung dari Excel.</p></div>
        <div class="card"><h3>✅ Validasi otomatis</h3><p>Deteksi garis berpotongan, titik kurang, luas nol, lintang-bujur tertukar, dan lokasi di luar Indonesia.</p></div>
        <div class="card"><h3>🔁 Konverter</h3><p>KML/KMZ dari Google Earth / My Maps, GeoJSON, dan Shapefile lama bisa diimpor dan diedit ulang.</p></div>
        <div class="card"><h3>🔒 Privasi</h3><p>Tanpa akun. Pekerjaan tersimpan di browser Anda dan file tidak disimpan di server.</p></div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.hero {
  background: radial-gradient(1200px 400px at 80% -10%, rgb(245 180 60 / 22%), transparent),
    linear-gradient(160deg, #0f5c4d 0%, #0b4339 100%);
  color: #fff;
}
.hero-inner { max-width: 1040px; margin: 0 auto; padding: 72px 20px 80px; }
.pill { display: inline-block; background: rgb(255 255 255 / 12%); padding: 4px 12px; border-radius: 99px; font-size: 13px; color: #d8ebe6; }
.hero h1 { font-size: clamp(28px, 4.4vw, 46px); max-width: 820px; margin: 18px 0 16px; letter-spacing: -0.5px; }
.hero h1 span { color: var(--accent); }
.hero p { font-size: 17px; color: #d8ebe6; max-width: 720px; }
.cta { margin-top: 28px; flex-wrap: wrap; }
.ghost { background: transparent; color: #fff; border-color: rgb(255 255 255 / 40%); }
.ghost:hover { background: rgb(255 255 255 / 10%); }
h2 { margin-top: 24px; }
.steps { list-style: none; counter-reset: s; padding: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 12px; margin: 16px 0 40px; }
.steps li { counter-increment: s; background: #fff; border: 1px solid var(--line); border-radius: var(--radius); padding: 16px; display: flex; flex-direction: column; gap: 4px; }
.steps li::before { content: counter(s); width: 28px; height: 28px; border-radius: 50%; background: var(--brand); color: #fff; display: inline-flex; align-items: center; justify-content: center; font-weight: 700; margin-bottom: 6px; }
.steps span { color: var(--ink-2); font-size: 14px; }
.features { display: grid; grid-template-columns: repeat(auto-fit, minmax(280px, 1fr)); gap: 12px; margin-top: 16px; }
.features .card { padding: 18px; }
.features h3 { font-size: 16px; }
.features p { margin: 0; color: var(--ink-2); font-size: 14px; }
</style>
