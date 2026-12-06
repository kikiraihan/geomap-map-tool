# Deploy GeoMap Tools ke VPS geomap.id (`tools.geomap.id`)

GeoMap Tools berjalan di **VPS yang sama** dengan website utama **geomap.id** (repo
`kikiraihan/geomap`, Laravel di `/var/www/geomap`). Keduanya tidak saling mengganggu: folder, nama
project compose, container, volume, network, dan port berbeda. Pola CI/CD diambil dari
`kikiraihan/pancar` (backup → pull → build → health check → rollback otomatis).

| | geomap.id | **GeoMap Tools** |
|---|---|---|
| Folder | `/var/www/geomap` | **`/var/www/geomap-tools`** |
| Domain | geomap.id | **tools.geomap.id** |
| Project compose | (nama folder) `geomap` | **`geomaptools`** |
| Container | `geomap-app`, `geomap-nginx`, `geomap-pgsql` | **`geomaptools-app`, `geomaptools-db`** |
| Port host `127.0.0.1` | **8080** (nginx), **5432** (pgsql) | **8085** (app), db **acak** |
| Workflow deploy | `deploy.yml` → `make deploy` | `deploy.yml` → `scripts/deploy.sh` |

```
GitHub push ke main
   │
   ▼
CI (ci.yml): gofmt · go vet · go test + PostgreSQL · govulncheck · npm test · vite build · docker build · compose config
   │ hijau
   ▼
Deploy (deploy.yml): SSH → /var/www/geomap-tools/scripts/deploy.sh
   ├─ tolak bila .env tidak ada / PUBLIC_URL bukan https / DOKU_BASE_URL (mode uji) terisi
   ├─ backup PostgreSQL → backups/geomaptools-predeploy-<ts>.sql.gz (10 terakhir disimpan)
   ├─ git fetch + reset --hard origin/main
   ├─ docker compose build → up -d   (migrasi SQL otomatis saat app start)
   ├─ health check http://127.0.0.1:8085/api/health (termasuk ping database)
   └─ gagal build / health → rollback otomatis ke commit sebelumnya
```

## 0. Aturan saat bekerja di VPS (website utama sedang jalan)

- **Jangan** `docker compose down/restart/up` di `/var/www/geomap`; jangan `docker system prune`,
  `docker volume prune`, atau menghapus container/volume yang namanya tidak berawalan `geomaptools`.
- **Jangan** mengedit server block nginx `geomap` atau `/etc/nginx/nginx.conf`. Tools hanya menambah
  **satu file baru** `/etc/nginx/sites-available/tools.geomap.id`.
- nginx host hanya di-`reload`, dan hanya kalau `sudo nginx -t` sukses (jangan `restart`/`stop`).
- Semua port tools hanya `127.0.0.1` (bukan `0.0.0.0`).

## 1. Pre-flight (hanya membaca)

```bash
docker version --format '{{.Server.Version}}' && docker compose version
free -h && df -h /
sudo ss -ltnp | grep -E '127.0.0.1:(80[0-9][0-9])' || true
for p in 8085 8086 8087 8088; do ss -ltn "sport = :$p" | grep -q LISTEN && echo "$p: TERPAKAI" || echo "$p: bebas"; done
docker ps --format 'table {{.Names}}\t{{.Status}}\t{{.Ports}}'
sudo nginx -t
```

- Pakai **8085** bila bebas; bila terpakai pakai port bebas berikutnya dan samakan di `.env`
  (`APP_PORT`) **dan** `proxy_pass` nginx (§3).
- Build image butuh RAM ± 1 GB (Node + Go). Kalau RAM tersedia < 1 GB, tambah swap dulu.

## 2. Persiapan sekali di VPS

### 2.1 Akses baca GitHub (repo private → deploy key read-only)

```bash
ssh-keygen -t ed25519 -C "vps-geomap-tools-readonly" -f ~/.ssh/github_geomap_tools -N ""
cat ~/.ssh/github_geomap_tools.pub   # → GitHub repo geomap-map-tool → Settings → Deploy keys (read-only)
cat >> ~/.ssh/config <<'CFG'

Host github-geomap-tools
	HostName github.com
	User git
	IdentityFile ~/.ssh/github_geomap_tools
	IdentitiesOnly yes
CFG
ssh -T git@github-geomap-tools   # "Hi kikiraihan/geomap-map-tool! You've successfully authenticated..."
```

### 2.2 Clone & `.env`

```bash
sudo mkdir -p /var/www/geomap-tools && sudo chown $USER /var/www/geomap-tools
git clone git@github-geomap-tools:kikiraihan/geomap-map-tool.git /var/www/geomap-tools
cd /var/www/geomap-tools && git checkout main
chmod +x scripts/*.sh
cp .env.example .env
openssl rand -hex 24   # → DB_PASSWORD
nano .env              # isi DB_PASSWORD, DOKU_CLIENT_ID/SECRET_KEY (§5), CONTACT_EMAIL, PARCEL_* (§6)
chmod 600 .env
```

> `DB_PASSWORD` hanya berlaku saat volume database pertama kali dibuat. Kalau diganti setelahnya,
> ganti juga di PostgreSQL (`make psql` → `ALTER USER geomaptools PASSWORD '...'`).

### 2.3 Jalankan pertama kali

```bash
make up         # build + up (± 3–5 menit pertama kali)
make health     # {"status":"ok"}
make ps
# Akun dashboard admin pertama (superadmin). Password min. 10 karakter.
make admin EMAIL=admin@geomap.web.id PASSWORD='ganti-dengan-password-kuat'
```

Dashboard: `https://tools.geomap.id/admin`. Admin lain dibuat dari menu **Akun Admin** (jangan
berbagi satu akun). Lupa password admin → jalankan `make admin` lagi dengan email yang sama
(password diganti, akun diaktifkan, sesi lama dihapus).

## 3. DNS + nginx host + SSL

1. DNS (registrar / Cloudflare) zona `geomap.id`: `A tools` → IP VPS yang sama dengan
   `geomap.id`. Kalau memakai Cloudflare proxied, SSL mode **Full (strict)**.
2. Pasang server block (pola sama dengan `_how_to/deploy-server.md` di repo geomap):

```bash
sudo cp /var/www/geomap-tools/deploy/nginx-host-tools.conf /etc/nginx/sites-available/tools.geomap.id
sudo ln -s /etc/nginx/sites-available/tools.geomap.id /etc/nginx/sites-enabled/
sudo nginx -t
sudo systemctl reload nginx
curl -I http://tools.geomap.id
sudo certbot --nginx -d tools.geomap.id
```

Setelah certbot, cek blok 443 yang ditambahkan masih memuat `client_max_body_size 25m` dan
`proxy_set_header X-Real-IP` (dibutuhkan batas per IP paket gratis). `TRUST_PROXY=true` di `.env`.

### 3.1 Redirect domain lama `tools.geomap.web.id`

Domain utama pindah dari `geomap.web.id` ke `geomap.id` (Desember 2026). Domain lama tetap
diperpanjang dan server block-nya **jangan dihapus** — tautan lama dan endpoint lama harus tetap
diarahkan ke domain baru (minimal 1 tahun, idealnya selamanya).

- `http(s)://tools.geomap.web.id/...` → **301** (langsung satu kali) ke `https://tools.geomap.id/...` (path + query ikut).
- `tools.geomap.web.id/api/*` → **308** (bukan 301) supaya request `POST` (mis. notifikasi
  pembayaran) tidak berubah jadi `GET`.
- Sertifikat `tools.geomap.web.id` tetap diperpanjang certbot; tanpa itu redirect HTTPS gagal.

Contoh server block (file terpisah, mis. `/etc/nginx/sites-available/tools.geomap.web.id-redirect`):

```nginx
server {
    listen 80;
    listen 443 ssl;
    server_name tools.geomap.web.id;

    ssl_certificate     /etc/letsencrypt/live/tools.geomap.web.id/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/tools.geomap.web.id/privkey.pem;

    location /api/ {
        return 308 https://tools.geomap.id$request_uri;
    }

    location / {
        return 301 https://tools.geomap.id$request_uri;
    }
}
```

Cek: `curl -sI https://tools.geomap.web.id/admin` → `301`, `Location: https://tools.geomap.id/admin`;
`curl -sI -X POST https://tools.geomap.web.id/api/health` → `308`.

## 4. CI/CD GitHub Actions

### 4.1 Secret repo `kikiraihan/geomap-map-tool` (Settings → Secrets and variables → Actions)

| Secret | Isi |
|---|---|
| `SSH_HOST` | IP VPS (sama dengan secret `SSH_HOST` repo geomap) |
| `SSH_USER` | user deploy (bisa docker tanpa sudo; di repo geomap namanya `SSH_USERNAME`) |
| `SSH_PRIVATE_KEY` | private key GitHub Actions → VPS (boleh sama dengan repo geomap, lebih aman key baru §4.2) |
| `SSH_KNOWN_HOSTS` | hasil `ssh-keyscan -H <ip>` (disarankan) |
| `SSH_PORT` | opsional, default 22 |
| `APP_DIR` | opsional, default `/var/www/geomap-tools` |

Buat juga **Environment `production`** (Settings → Environments) — bisa diberi *required reviewer*
supaya deploy produksi perlu persetujuan.

### 4.2 (Disarankan) key Actions khusus, dikunci ke deploy `main`

```bash
ssh-keygen -t ed25519 -C "github-actions-geomap-tools" -f ~/gha_geomap_tools -N ""
cat ~/gha_geomap_tools        # → secret SSH_PRIVATE_KEY, lalu hapus file ini dari VPS
# Tambahkan public key ke ~/.ssh/authorized_keys user deploy, DIAWALI forced command:
echo "command=\"/var/www/geomap-tools/scripts/ci-deploy-gate.sh\",no-port-forwarding,no-X11-forwarding,no-agent-forwarding,no-pty $(cat ~/gha_geomap_tools.pub)" >> ~/.ssh/authorized_keys
rm ~/gha_geomap_tools ~/gha_geomap_tools.pub
```

Dengan forced command, key itu hanya bisa menjalankan `scripts/deploy.sh` untuk branch `main` di
folder ini — tidak bisa membuka shell atau menyentuh website utama.

### 4.3 Branch

Workflow `deploy.yml` hanya jalan dari `main` (push atau *Run workflow* manual). Merge PR ke `main`
→ CI → deploy otomatis. `ci.yml` jalan di setiap PR.

## 5. DOKU (pembayaran Akses Penuh)

1. Masuk **DOKU Back Office** → aktifkan **DOKU Checkout** (sandbox dulu). Siapkan halaman
   `https://tools.geomap.id/syarat-ketentuan` dan `/kebijakan-privasi` (sudah ada, tinjau isinya).
2. Ambil **Client ID** dan **Secret Key** → `DOKU_CLIENT_ID`, `DOKU_SECRET_KEY`, `DOKU_ENV=sandbox` di `.env`.
3. Daftarkan **Notification URL**: `https://tools.geomap.id/api/payments/doku/notify`.
4. `make deploy` (atau `docker compose up -d`) supaya env baru terbaca.
5. Uji sandbox: masuk → ⚡ Akses Penuh → pilih paket → bayar di simulator DOKU → kembali ke `/akun`
   → status **Lunas**, label **PENUH** di menu.
6. Produksi: ganti kredensial production + `DOKU_ENV=production`, daftarkan Notification URL yang
   sama di Back Office production.

Keamanan (pola Pancar): akses **hanya** ditambah setelah notifikasi bertanda tangan valid **dan**
Check Status API DOKU menyatakan `SUCCESS` dengan invoice & nominal sama; redirect browser tidak
pernah dipercaya. Kalau notifikasi tidak sampai, app mengecek order pending setiap ± 2 menit.
Endpoint `/api/payments/*` jangan dilindungi Cloudflare Access / basic auth.

**Harga paket** ada di tabel `plans` (bawaan: Harian Rp 29.000 / 24 jam, Mingguan Rp 99.000 / 7 hari
— populer, Bulanan Rp 249.000 / 28 hari):

```bash
make plans
make plan-price CODE=daily PRICE=29000
```

**Batas paket gratis** di `.env`: `FREE_DAILY_DOWNLOADS=1`, `FREE_MAX_AREA_M2=100`,
`FREE_DAILY_DOWNLOADS_PER_IP=3` → `docker compose up -d` setelah mengubah.

## 6. Batas persil (magnet) & disclaimer

- Magnet selalu jalan ke poligon pengguna sendiri dan **peta referensi** yang diimpor pengguna
  (tombol "🧲 Impor peta referensi" — KML/KMZ/GeoJSON/SHP zip).
- Lapisan **batas persil** server aktif bila `PARCEL_SOURCE_URL` diisi: URL template yang
  mengembalikan GeoJSON per bbox WGS 84, mis. WFS
  `https://host/geoserver/ows?service=WFS&version=1.0.0&request=GetFeature&typeName=ns:persil&outputFormat=application/json&srsName=EPSG:4326&bbox={minx},{miny},{maxx},{maxy},EPSG:4326`
  atau ArcGIS `.../FeatureServer/0/query?f=geojson&where=1%3D1&geometryType=esriGeometryEnvelope&inSR=4326&outSR=4326&geometry={minx},{miny},{maxx},{maxy}`.
  App memuatnya per petak ± 1 km pada zoom ≥ `PARCEL_MIN_ZOOM`, membuang atribut (data pemilik),
  dan meng-cache 6 jam.
- **Pastikan Anda berhak memakai sumber data tersebut** (izin/ketentuan penyedia). Disclaimer
  (`PARCEL_SOURCE_LINK`, `CONTACT_EMAIL`) tampil sekali saat pertama membuka Digitasi dan bisa
  dibuka lagi dari tombol ⓘ di peta.

## 7. Operasional

```bash
make ps / make logs / make health / make version
make backup                                    # manual
make restore FILE=backups/geomaptools-predeploy-<ts>.sql.gz
make rollback                                  # ke commit sebelum deploy terakhir (atau SHA=...)
make grant EMAIL=pelanggan@mail.com HOURS=168 NOTE="transfer manual BCA"   # akses penuh manual
make password EMAIL=pelanggan@mail.com PASSWORD='password-baru'           # belum ada reset via email
make admin EMAIL=admin@geomap.web.id PASSWORD='...' ROLE=superadmin      # buat/reset akun admin
make psql
```

Sebagian besar operasional harian (beri akses manual, cek order DOKU, ubah harga, blokir pengguna,
ubah batas gratis / sumber persil / pengumuman) bisa dilakukan dari dashboard `/admin` — semuanya
tercatat di **Log Audit**. Nilai di **Pengaturan** menimpa `.env`; tombol "↺ .env" mengembalikannya.

Rollback hanya memundurkan **kode**; migrasi SQL tidak ikut mundur — kalau perlu, restore backup
pre-deploy.

## 8. Tautan dari geomap.id (opsional)

Repo `geomap` tidak perlu diubah agar tools berjalan. Kalau ingin menautkan, tambahkan menu/produk
"Tools" yang mengarah ke `https://tools.geomap.id` lewat admin Filament (Produk / Landing Page).
