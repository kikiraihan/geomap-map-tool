# GeoMap KKPR — Pembuat Shapefile Polygon untuk OSS RBA

Website tool gratis untuk membuat **Shapefile Polygon** posisi lokasi usaha yang siap diunggah ke kolom
**Unggah Polygon Posisi Lokasi** (KKPR) di **OSS RBA** — tanpa instal aplikasi GIS.

- Sistem koordinat **WGS 84**, proyeksi **WGS 1984 Web Mercator Auxiliary Sphere** (EPSG:3857) — atau WGS 84 geografis (EPSG:4326).
- Output **.zip** berisi `.shp .shx .dbf .prj .cpg` langsung di root zip.
- Validasi: ring tertutup, minimal 3 titik, tanpa self-intersection/spike, luas > 0, koordinat valid, peringatan di luar Indonesia / lebih dari 1 poligon.
- Luas dihitung pada **elipsoid WGS 84** (identik di frontend & backend, selisih < 0,05 m² dibanding pyproj).

## Fitur

| Halaman | Fungsi |
|---|---|
| `/digitasi` | Cari lokasi (Nominatim/koordinat/GPS), gambar poligon/persegi, edit/drag/rotate/potong (lubang), input koordinat (desimal, DMS, UTM 46–54, paste Excel), tabel koordinat yang bisa diedit, atribut nama/keterangan, validasi, unduh SHP/KML/GeoJSON/CSV. Pekerjaan tersimpan otomatis di browser (localStorage). |
| `/konverter` | KML / KMZ / GeoJSON / SHP zip → Shapefile .zip, dengan pratinjau & validasi. |
| `/panduan` | Spesifikasi file, langkah unggah di OSS RBA, FAQ. |

Peta dasar (semua gratis): **Esri World Imagery** (satelit, default), OpenStreetMap, Carto, OpenTopoMap,
plus overlay label Esri. Google Satelit dapat diaktifkan dengan `VITE_ENABLE_GOOGLE_TILES=1`, namun akses tile Google
tanpa Map Tiles API melanggar ToS Google — tidak direkomendasikan.

## Struktur

```
backend/                 Go 1.24, hanya stdlib
  cmd/server             entrypoint (flag -addr, -static; env PORT, STATIC_DIR)
  internal/geo           proyeksi 4326↔3857, luas elipsoid, validasi & normalisasi
  internal/shapefile     writer & reader SHP/SHX/DBF/PRJ/CPG
  internal/kml           parser KML/KMZ
  internal/geojson       codec GeoJSON
  internal/api           HTTP handler + penyajian SPA
frontend/                Vue 3 + Vite + Leaflet + Leaflet-Geoman
_todo/initial            rencana (PLAN.md) & tracker implementasi (TRACKER.md)
```

## API

| Method | Path | Keterangan |
|---|---|---|
| GET | `/api/health` | health check |
| POST | `/api/validate` | body GeoJSON → laporan validasi + luas |
| POST | `/api/export/shp?crs=3857\|4326&name=` | body GeoJSON → `.zip` (422 + laporan bila tidak valid) |
| POST | `/api/import` | multipart `file` (.kml/.kmz/.geojson/.json/.zip) → GeoJSON + laporan |
| POST | `/api/convert?crs=&name=` | multipart `file` → `.zip` shapefile |

Atribut DBF: `ID`, `NAMA` (C100), `KET` (C254), `LUAS_M2` (N19,2), `LUAS_HA` (N19,4). Encoding UTF-8 (`.cpg`).

## Menjalankan

Prasyarat: Go ≥ 1.22, Node ≥ 20.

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

Docker:

```bash
docker build -t geomap-kkpr . && docker run -p 8080:8080 geomap-kkpr
```

Tes:

```bash
make test
```

## Catatan

- Ketentuan teknis OSS/ATR-BPN dapat berubah; cek petunjuk terbaru di oss.go.id.
- Nominatim dibatasi ±1 permintaan/detik dan wajib atribusi OSM. Untuk trafik tinggi pertimbangkan self-host Nominatim/Photon.
