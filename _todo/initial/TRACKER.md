# Tracker Implementasi

Legenda: ✅ selesai · 🚧 berjalan · ⬜ belum

Terakhir diperbarui: 2026-12-06

| # | Milestone | Status | Catatan |
|---|---|---|---|
| M0 | Setup repo, plan, tracker | ✅ | `_todo/initial/PLAN.md`, `.gitignore` |
| M1 | Backend geo (proyeksi, luas, validasi) + test | ✅ | `backend/internal/geo` — luas elipsoid WGS 84 (cocok pyproj < 0,05 m²), deteksi self-intersection & spike, normalisasi orientasi ESRI |
| M2 | Shapefile writer/reader + test | ✅ | `backend/internal/shapefile` — diverifikasi pyshp + pyproj (PRJ → EPSG:3857) |
| M3 | KML/KMZ parser + test | ✅ | `backend/internal/kml` — Polygon, hole, MultiGeometry, LineString tertutup |
| M4 | HTTP API + static serving + test | ✅ | `backend/internal/api` — /validate, /export/shp, /import, /convert, SPA fallback |
| M5 | Frontend peta, basemap, search, draw/edit | ✅ | Leaflet + Geoman (bahasa Indonesia), Esri/OSM/Carto/OpenTopo, Nominatim, GPS, nomor titik |
| M6 | Input koordinat manual, atribut, info luas | ✅ | Desimal/DMS/UTM/paste Excel/CSV, tabel koordinat editable, luas-keliling-jumlah titik |
| M7 | Validasi, export, import, konverter, panduan | ✅ | SHP (3857/4326), KML, GeoJSON, CSV; halaman Konverter & Panduan; simpan otomatis localStorage |
| M8 | Makefile, Dockerfile, README, uji E2E | ✅* | E2E Playwright lulus (input koordinat → gambar → validasi → unduh → konverter), zip diverifikasi pyshp. *Dockerfile belum diuji (tidak ada Docker daemon di environment ini) |
| M9 | Akun, paket Gratis/Akses Penuh, pembayaran DOKU | ✅ | `backend/internal/billing` — gratis 1 poligon/hari & luas < 100 m², Akses Penuh Harian/Mingguan/Bulanan via DOKU Checkout (pola pancar). Semua unduhan lewat server |
| M10 | Disclaimer & magnet (snapping) ke batas persil / peta referensi | ✅ | Geoman snapping (vertex diprioritaskan, Alt untuk lepas), `internal/parcels` proxy GeoJSON per bbox |
| M11 | CI/CD + panduan deploy tools.geomap.web.id | ✅ | `.github/workflows/{ci,deploy}.yml`, `scripts/deploy.sh` (backup, health check, rollback), `DEPLOY.md` |
| M12 | Dashboard admin `/admin` (pola pancar) | ✅ | `internal/admin` + `internal/settings`, migrasi `002_admin.sql`; 11 halaman Vue (`views/admin/*`), peran support/finance/superadmin, log audit; `make admin` |

## Hasil verifikasi
- `go test ./...` — geo, shapefile, kml, api: lulus
- `npm test` — parser koordinat (desimal/DMS/UTM vs pyproj) & luas: 8/8 lulus
- E2E: tidak ada error JS; zip berisi 5 file di root; DBF `NAMA`, `LUAS_M2` benar
- Tampilan desktop & mobile (390px) dicek via screenshot
- Dashboard admin: `TestAdminFlow` (PostgreSQL) — login, peran, pengaturan dinamis, beri/cabut akses, blokir, audit; E2E Playwright semua halaman `/admin`

## Belum / ide lanjutan
- ⬜ Reset password lewat email & login Google (sementara: `make password`)
- ✅ Admin UI → dashboard `/admin` (M12)
- ⬜ Ekspor CSV laporan order/pengguna dari dashboard
- ⬜ 2FA (TOTP) untuk akun admin
- ⬜ Isi `PARCEL_SOURCE_URL` dengan sumber persil yang sah dipakai
- ⬜ Peringatan poligon saling tumpang tindih antar fitur
- ⬜ Uji unggah nyata ke OSS RBA (butuh akun OSS)
- ⬜ Overlay batas administrasi / RTRW (butuh sumber data resmi)
- ⬜ Cetak peta lokasi (PDF) & ekspor DXF
- ⬜ Rate limit API & self-host geocoder untuk produksi
