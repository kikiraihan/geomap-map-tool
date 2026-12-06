<template>
  <div class="page guide">
    <h1>Panduan Unggah Polygon KKPR di OSS RBA</h1>

    <div class="alert alert--info">
      Ketentuan teknis dapat berubah sewaktu-waktu. Selalu cek petunjuk terbaru pada laman OSS
      (<a href="https://oss.go.id" target="_blank" rel="noopener">oss.go.id</a>) dan Kementerian ATR/BPN.
    </div>

    <h2>Spesifikasi file yang dihasilkan</h2>
    <table class="tbl">
      <tbody>
        <tr><th>Tipe geometri</th><td>Polygon (bukan titik/garis)</td></tr>
        <tr><th>Datum</th><td>WGS 84</td></tr>
        <tr><th>Proyeksi (default)</th><td>WGS 1984 Web Mercator Auxiliary Sphere — EPSG:3857 (satuan meter)</td></tr>
        <tr><th>Proyeksi alternatif</th><td>WGS 84 Geografis — EPSG:4326 (derajat), bila diminta</td></tr>
        <tr><th>Format</th><td>.zip berisi <code>.shp</code>, <code>.shx</code>, <code>.dbf</code>, <code>.prj</code>, <code>.cpg</code> langsung di root (tanpa folder)</td></tr>
        <tr><th>Atribut (.dbf)</th><td><code>ID</code>, <code>NAMA</code>, <code>KET</code>, <code>LUAS_M2</code>, <code>LUAS_HA</code> (luas geodesik)</td></tr>
        <tr><th>Orientasi</th><td>Batas luar searah jarum jam, lubang berlawanan (standar ESRI), ring tertutup</td></tr>
      </tbody>
    </table>

    <h2>Langkah membuat polygon</h2>
    <ol>
      <li>Buka menu <RouterLink to="/digitasi">Digitasi Poligon</RouterLink>.</li>
      <li>Cari lokasi usaha dengan nama tempat/alamat, koordinat (mis. <code>-6.1754, 106.8272</code>), atau tombol GPS.</li>
      <li>Perbesar peta hingga batas lahan/bangunan terlihat jelas pada citra satelit.</li>
      <li>Klik <b>Gambar poligon</b>, lalu klik setiap sudut lahan berurutan. Klik titik pertama untuk menutup poligon.
        Alternatif: <b>Input koordinat</b> dari hasil ukur GPS / sertifikat, atau <b>Impor file</b> KML/KMZ.</li>
      <li>Isi <b>Nama lokasi</b>, periksa luas. Gunakan <b>Edit titik di peta</b> atau tabel koordinat untuk koreksi.</li>
      <li>Klik <b>Validasi</b>. Perbaiki bila ada kesalahan (klik pesan untuk menuju lokasi masalah).</li>
      <li>Klik <b>Unduh Shapefile (.zip)</b>.</li>
    </ol>

    <h2>Langkah unggah di OSS RBA</h2>
    <ol>
      <li>Masuk ke akun OSS RBA, pilih perizinan berusaha / KKPR sesuai usaha Anda.</li>
      <li>Pada bagian data lokasi usaha, temukan kolom <b>Unggah Polygon Posisi Lokasi</b>.</li>
      <li>Unggah file <b>.zip</b> hasil unduhan <b>tanpa diekstrak</b> dan tanpa mengganti nama file di dalamnya.</li>
      <li>Pastikan poligon tampil di peta OSS pada posisi yang benar dan luasnya sesuai dengan luas lahan yang diisikan.</li>
    </ol>

    <h2>Tips &amp; masalah umum</h2>
    <dl>
      <dt>Poligon muncul di laut / negara lain</dt>
      <dd>Lintang dan bujur kemungkinan tertukar. Lintang Indonesia berkisar −11 s.d. 6, bujur 95 s.d. 141.
        Pada dialog input koordinat pilih urutan kolom yang benar.</dd>
      <dt>Ditolak karena "self-intersection"</dt>
      <dd>Urutan titik saling menyilang (bentuk dasi kupu-kupu). Urutkan titik mengelilingi lahan, atau gunakan tombol ⇅ dan edit titik.</dd>
      <dt>Luas berbeda dengan sertifikat</dt>
      <dd>Luas pada tool dihitung secara geodesik dari koordinat. Perbedaan kecil wajar; perbedaan besar menandakan titik kurang akurat.</dd>
      <dt>Harus satu poligon?</dt>
      <dd>Umumnya OSS RBA meminta satu poligon per lokasi usaha. Jika lahan terdiri dari beberapa bidang, ikuti arahan petugas/OSS.</dd>
      <dt>Data koordinat dalam UTM</dt>
      <dd>Gunakan tab <b>UTM</b> pada dialog input koordinat dan pilih zona (46–54) serta belahan bumi yang sesuai.</dd>
    </dl>
  </div>
</template>

<style scoped>
.guide h2 { margin-top: 32px; }
.guide ol li, .guide dd { color: var(--ink-2); margin-bottom: 6px; }
.tbl { width: 100%; border-collapse: collapse; background: #fff; border: 1px solid var(--line); border-radius: var(--radius); overflow: hidden; }
.tbl th, .tbl td { text-align: left; padding: 9px 12px; border-bottom: 1px solid var(--line); font-size: 14px; vertical-align: top; }
.tbl th { width: 200px; background: #f6f8f7; color: var(--ink-2); font-weight: 600; }
dt { font-weight: 600; margin-top: 14px; }
dd { margin: 4px 0 0; }
</style>
