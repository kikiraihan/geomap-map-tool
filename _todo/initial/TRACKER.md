# Tracker Implementasi

Legenda: ✅ selesai · 🚧 berjalan · ⬜ belum

| # | Milestone | Status | Catatan |
|---|---|---|---|
| M0 | Setup repo, plan, tracker | ✅ | `_todo/initial/PLAN.md`, `.gitignore` |
| M1 | Backend geo (proyeksi, luas, validasi) + test | ✅ | `backend/internal/geo` — luas geodesik = algoritma turf, deteksi self-intersection & spike |
| M2 | Shapefile writer/reader + test | ✅ | `backend/internal/shapefile` — diverifikasi pyshp + pyproj (PRJ → EPSG:3857) |
| M3 | KML/KMZ parser + test | ✅ | `backend/internal/kml` — Polygon, hole, MultiGeometry, LineString tertutup |
| M4 | HTTP API + static serving + test | ✅ | `backend/internal/api` — /validate, /export/shp, /import, /convert |
| M5 | Frontend peta, basemap, search, draw/edit | 🚧 | |
| M6 | Input koordinat manual, atribut, info luas | ⬜ | |
| M7 | Validasi, export, import, konverter, panduan | ⬜ | |
| M8 | Makefile, Dockerfile, README, uji E2E | ⬜ | |
