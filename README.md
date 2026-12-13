# GeoMap KKPR — Pembuat Shapefile Polygon untuk OSS RBA

Website tool gratis untuk membuat **Shapefile Polygon** posisi lokasi usaha yang siap diunggah ke kolom
**Unggah Polygon Posisi Lokasi** (KKPR) di **OSS RBA** — tanpa instal aplikasi GIS.

- Sistem koordinat **WGS 84**, proyeksi **WGS 1984 Web Mercator Auxiliary Sphere** (EPSG:3857) — atau WGS 84 geografis (EPSG:4326).
- Output **.zip** berisi `.shp .shx .dbf .prj .cpg` langsung di root zip.
- Validasi: ring tertutup, minimal 3 titik, tanpa self-intersection/spike, luas > 0, koordinat valid, peringatan di luar Indonesia / lebih dari 1 poligon.
- Luas dihitung pada **elipsoid WGS 84** (identik di frontend & backend, selisih < 0,05 m² dibanding pyproj).
- Produksi: **https://tools.geomap.id** (VPS yang sama dengan geomap.id) — lihat [`DEPLOY.md`](DEPLOY.md).

## Paket & pembayaran

| Paket | Ketentuan |
|---|---|
| **Gratis** (perlu akun) | 1x download per hari (WIB), luas total poligon **< 100 m²**. Poligon yang sama boleh diunduh ulang dalam format lain di hari yang sama. |
| **Akses Penuh** | Download sepuasnya, luas tanpa batas. Harian Rp 29.000 (24 jam) · Mingguan Rp 99.000 (7 hari) · Bulanan Rp 249.000 (28 hari). Bayar lewat **DOKU Checkout** (QRIS, VA bank, e-wallet, minimarket), tidak diperpanjang otomatis. |

Semua unduhan (SHP, KML, GeoJSON, CSV, dan Konverter) dibuat di server dan diperiksa batas paketnya
(`backend/internal/billing`). Batas gratis diatur di `.env` (`FREE_DAILY_DOWNLOADS`, `FREE_MAX_AREA_M2`),
harga di tabel `plans` (`make plan-price`). Pola pembayaran sama dengan `kikiraihan/pancar`.
Keduanya juga bisa diubah dari **dashboard admin** tanpa deploy ulang.

## Dashboard admin (`/admin`)

Akun admin terpisah dari akun pengguna (cookie `gmt_admin`, sesi 12 jam). Buat admin pertama di server:
`make admin EMAIL=admin@geomap.web.id PASSWORD='min-10-karakter'` lalu buka `https://tools.geomap.id/admin`.

| Halaman | Isi |
|---|---|
| Overview | pendapatan (hari ini/7/30 hari/total), pengguna, Akses Penuh aktif, unduhan, grafik 14 hari, peringatan konfigurasi |
| Pengguna + detail | cari/filter; beri/atur/cabut Akses Penuh, blokir, paksa keluar, set password, catatan internal; riwayat order/akses/unduhan/log |
| Unduhan | semua unduhan + statistik per format |
| Order & Pembayaran | filter status/invoice/email, ringkasan, "Cek DOKU" manual |
| Riwayat Akses | semua penambahan/perubahan Akses Penuh (DOKU, manual, diubah admin) |
| Paket & Harga | ubah harga/durasi/label populer, aktif/nonaktif, paket baru |
| Pengaturan | batas paket gratis, buka/tutup pembelian, sumber persil (magnet), pengumuman banner, email kontak — menimpa `.env`, langsung berlaku |
| Akun Admin | tambah admin, ubah peran, reset password, nonaktifkan (superadmin) |
| Log Audit | setiap tindakan admin tercatat |

Peran: **support** (lihat data, blokir/catatan/password pengguna) → **finance** (+ akses penuh, order, paket)
→ **superadmin** (+ pengaturan & akun admin).

## Magnet (snapping) & disclaimer

Saat menggambar/mengedit, titik **menempel otomatis** ke sudut (diprioritaskan) atau garis batas persil
dan peta referensi — seperti magnet. Tahan **Alt** atau geser kursor menjauh (> 18 px) untuk melepas.
Sumber magnet: poligon sendiri, file **peta referensi** yang diimpor pengguna, dan lapisan **batas persil**
dari server (`PARCEL_SOURCE_URL`, GeoJSON per bbox). Disclaimer batas persil tampil saat pertama membuka
Digitasi (tombol ⓘ di peta untuk membuka lagi).

## Fitur

| Halaman | Fungsi |
|---|---|
| `/digitasi` | Cari lokasi (Nominatim/koordinat/GPS), gambar poligon/persegi, edit/drag/rotate/potong (lubang), input koordinat (desimal, DMS, UTM 46–54, paste Excel), tabel koordinat yang bisa diedit, atribut nama/keterangan, validasi, unduh SHP/KML/GeoJSON/CSV. Pekerjaan tersimpan otomatis di browser (localStorage). |
| `/konverter` | KML / KMZ / GeoJSON / SHP zip → Shapefile .zip, dengan pratinjau & validasi. |
| `/panduan` | Spesifikasi file, langkah unggah di OSS RBA, FAQ. |
| `/akun` | Status paket, riwayat pembayaran (tujuan kembali dari DOKU). |
| `/syarat-ketentuan`, `/kebijakan-privasi` | Halaman legal ringkas (tinjau sebelum produksi). |

Peta dasar (semua gratis): **Esri World Imagery** (satelit, default), OpenStreetMap, Carto, OpenTopoMap,
**Rupabumi Indonesia** (BIG), **OpenFreeMap** (vektor, maplibre-gl dimuat saat dipilih),
plus overlay label Esri. Overlay tematik **Pola Ruang** & **Peta Dasar Pertanahan** muncul bila URL-nya
diisi (`POLA_RUANG_URL` / `PETA_PERTANAHAN_URL` atau dashboard admin → Pengaturan; tile XYZ atau WMS). Google (Satellite/Street/Terrain/Hybrid) aktif bawaan; matikan dengan `VITE_ENABLE_GOOGLE_TILES=0` di `.env` root lalu rebuild image, namun akses tile Google
tanpa Map Tiles API melanggar ToS Google — tidak direkomendasikan.

## Struktur

```
backend/                 Go 1.24 (stdlib + pgx + x/crypto/bcrypt)
  cmd/server             entrypoint (flag -addr, -static; env PORT, STATIC_DIR)
  internal/geo           proyeksi 4326↔3857, luas elipsoid, validasi & normalisasi
  internal/shapefile     writer & reader SHP/SHX/DBF/PRJ/CPG
  internal/kml           parser KML/KMZ
  internal/geojson       codec GeoJSON
  internal/api           HTTP handler + penyajian SPA
  internal/billing       akun, sesi, kuota paket gratis, order DOKU
  internal/admin         API dashboard admin (/api/admin/*), peran & log audit
  internal/settings      pengaturan dinamis (tabel app_settings menimpa .env)
  internal/payments/doku klien DOKU Checkout (dari pancar)
  internal/parcels       proxy lapisan batas persil (magnet)
  internal/db            koneksi PostgreSQL + migrasi SQL ter-embed
frontend/                Vue 3 + Vite + Leaflet + Leaflet-Geoman
_todo/initial            rencana (PLAN.md) & tracker implementasi (TRACKER.md)
```

## API

| Method | Path | Keterangan |
|---|---|---|
| GET | `/api/health` | health check |
| POST | `/api/validate` | body GeoJSON → laporan validasi + luas |
| POST | `/api/export/shp?crs=3857\|4326&name=` | body GeoJSON → `.zip` (422 + laporan bila tidak valid; 401/402 batas paket) |
| POST | `/api/export?format=shp\|kml\|geojson\|csv&crs=&name=` | body GeoJSON → file (batas paket sama) |
| GET | `/api/config`, `/api/me`, `/api/plans` | konfigurasi publik, status akun & kuota, daftar paket |
| POST | `/api/auth/register`, `/api/auth/login`, `/api/auth/logout` | akun (cookie sesi HttpOnly) |
| GET/POST | `/api/orders`, `/api/orders/{id}/refresh` | beli Akses Penuh (DOKU), cek status |
| POST | `/api/payments/doku/notify` | notifikasi DOKU (signature diverifikasi) |
| GET | `/api/parcels?bbox=` | batas persil (GeoJSON) untuk magnet |
| * | `/api/admin/...` | dashboard admin: `auth/*`, `overview`, `users`, `orders`, `grants`, `downloads`, `plans`, `settings`, `admins`, `audit` |
| POST | `/api/import` | multipart `file` (.kml/.kmz/.geojson/.json/.zip) → GeoJSON + laporan |
| POST | `/api/convert?crs=&name=` | multipart `file` → `.zip` shapefile |

Atribut DBF: `ID`, `NAMA` (C100), `KET` (C254), `LUAS_M2` (N19,2), `LUAS_HA` (N19,4). Encoding UTF-8 (`.cpg`).

## Menjalankan

Prasyarat: Go ≥ 1.24, Node ≥ 20, PostgreSQL (opsional saat pengembangan: tanpa `DATABASE_URL`
server berjalan tanpa akun & tanpa batas paket).

```bash
make install
```

Mode pengembangan (dua terminal):

```bash
make dev-backend
```

```bash
make dev-frontend
```

Buka http://localhost:5173.

Produksi (satu binary menyajikan API + frontend di :8080):

```bash
make run
```

Docker (app + PostgreSQL, sama dengan produksi):

```bash
cp .env.example .env   # isi DB_PASSWORD, PUBLIC_URL=http://localhost:8085, APP_ENV=development
make up
```

Tes:

```bash
make test
```

Tes integrasi PostgreSQL (kuota gratis, pembayaran DOKU palsu, unduhan bersamaan):

```bash
make test-integration TEST_DB=postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable
```

## Catatan

- Ketentuan teknis OSS/ATR-BPN dapat berubah; cek petunjuk terbaru di oss.go.id.
- Nominatim dibatasi ±1 permintaan/detik dan wajib atribusi OSM. Untuk trafik tinggi pertimbangkan self-host Nominatim/Photon.
