# Rencana Implementasi — GeoMap Polygon Tool (Digitasi KKPR / OSS RBA)

## 1. Tujuan
Website tool gratis (tanpa instal GIS) agar user bisa membuat sendiri **Shapefile Polygon**
untuk kolom *Unggah Polygon Posisi Lokasi* di **OSS RBA (KKPR)**:

- Sistem koordinat **WGS 84**, proyeksi **WGS 1984 Web Mercator Auxiliary Sphere** (EPSG:3857, ESRI WKT `Mercator_Auxiliary_Sphere`).
- Output **.zip** berisi `.shp .shx .dbf .prj .cpg` — langsung siap unggah.
- Validasi mengikuti aturan umum KKPR ATR/BPN (poligon tertutup, tidak self-intersect, luas > 0, berada di wilayah Indonesia, 1 poligon per file).
- Bonus: konverter **KML/KMZ/GeoJSON → SHP** (mirip atlas.co) dan import SHP zip untuk diedit ulang.

> Catatan riset: situs referensi (studiopolygon.id, digitasi.studiopolygon.id, atlas.co) tidak bisa
> diakses dari environment ini (diblokir network policy). Flow disusun dari pengetahuan standar
> KKPR/OSS RBA dan pola umum tool digitasi tersebut.

## 2. Flow Pengguna (meniru pola digitasi.studiopolygon.id)
1. Buka halaman → peta dasar tampil (default citra satelit Esri, center Indonesia).
2. Cari lokasi (Nominatim/OSM) **atau** lompat ke koordinat (desimal / DMS) **atau** "lokasi saya" (GPS browser).
3. Gambar poligon (klik titik demi titik) / persegi, atau **input koordinat manual** (tabel lat/lng, paste dari Excel), atau **import** file (KML/KMZ/GeoJSON/SHP zip).
4. Edit vertex (drag, hapus, tambah), lihat **luas (m² / ha)**, keliling, jumlah titik secara realtime.
5. Isi atribut (Nama Lokasi / Keterangan).
6. Klik **Validasi** → daftar error/peringatan (self-intersection, luas 0, di luar Indonesia, dsb.).
7. Klik **Unduh SHP (.zip)** → file `nama_lokasi.zip` siap unggah ke OSS RBA.
8. Halaman **Konverter**: unggah KML/KMZ/GeoJSON → unduh SHP zip (pilih proyeksi 3857/4326).
9. Halaman **Panduan**: langkah unggah di OSS RBA + FAQ.

## 3. Tech Stack & Pilihan API (semua gratis)
| Kebutuhan | Pilihan | Alasan |
|---|---|---|
| Backend | Go 1.24, `net/http` stdlib, tanpa dependency eksternal | ringan, single binary |
| Frontend | Vue 3 + Vite | sesuai permintaan |
| Peta | Leaflet 1.9 | gratis, ringan |
| Drawing/Edit | Leaflet-Geoman Free (MIT) | draw/edit/drag vertex |
| Basemap satelit | **Esri World Imagery** (gratis dengan atribusi) | detail bagus di Indonesia |
| Basemap jalan | OpenStreetMap, CartoDB, OpenTopoMap | gratis |
| Google Maps | Tile Google **tanpa API key melanggar ToS**; disediakan opsional via ENV `VITE_GOOGLE_TILES=1` (risiko ditanggung). **Rekomendasi: Esri** | legal & gratis |
| Geocoding | Nominatim (OSM) — max 1 req/detik | gratis |
| Hitung luas/validasi di FE | Luas: rumus elipsoid WGS 84 sendiri (sama dengan backend); @turf/kinks untuk cek cepat | luas di layar = luas di .dbf |

## 4. Arsitektur
```
frontend/ (Vue)  --HTTP JSON/multipart-->  backend/ (Go)
                                             ├─ internal/geo        proyeksi 4326↔3857, luas geodesik, validasi
                                             ├─ internal/shapefile  writer & reader SHP/SHX/DBF/PRJ (pure Go)
                                             ├─ internal/kml        parser KML/KMZ
                                             ├─ internal/geojson    tipe GeoJSON
                                             └─ internal/api        HTTP handlers + serve static frontend
```

### API Endpoint
| Method | Path | Fungsi |
|---|---|---|
| GET | `/api/health` | health check |
| POST | `/api/validate` | body GeoJSON FeatureCollection → laporan validasi + luas |
| POST | `/api/export/shp?crs=3857\|4326&name=..` | body GeoJSON → `.zip` shapefile |
| POST | `/api/import` | multipart file (kml/kmz/geojson/json/zip shp) → GeoJSON 4326 |
| POST | `/api/convert?crs=..` | multipart file → langsung `.zip` shapefile |

### Atribut DBF
`ID (N)`, `NAMA (C 100)`, `KET (C 254)`, `LUAS_M2 (N 19,2)`, `LUAS_HA (N 19,4)`.

### Aturan Validasi
- Error: ring < 4 titik / < 3 titik unik, tidak tertutup (auto-close), self-intersection, luas ≈ 0, koordinat invalid (NaN/di luar ±180/±85).
- Peringatan: di luar bbox Indonesia (94–142 BT, -11–7 LU), lebih dari 1 poligon (OSS umumnya 1 poligon/berkas), titik duplikat berurutan (otomatis dibersihkan), luas sangat besar (> 100.000 ha).
- Normalisasi: outer ring searah jarum jam (standar ESRI), hole berlawanan.

## 5. Tahapan (Milestone)
- **M0** Setup repo, plan, tracker.
- **M1** Backend core: geo (proyeksi, luas, validasi) + unit test.
- **M2** Shapefile writer + reader + unit test (round-trip).
- **M3** KML/KMZ parser + unit test.
- **M4** HTTP API + serve static + test handler.
- **M5** Frontend: layout, peta, basemap switcher, search, draw/edit.
- **M6** Frontend: input koordinat manual (desimal/DMS/paste), atribut, info luas.
- **M7** Frontend: validasi, export, import, halaman konverter & panduan.
- **M8** Build terintegrasi (Makefile, Dockerfile), README, uji E2E (Playwright) dan verifikasi zip.

## 6. Pengembangan Lanjutan (belum di scope)
- Login & simpan proyek, overlay RTRW/batas administrasi (butuh data resmi), export PDF peta lokasi, export DXF/CSV.
