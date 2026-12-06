-- Akun, sesi login, paket akses penuh, pembayaran DOKU, dan catatan unduhan (kuota gratis).

CREATE TABLE users (
    id             BIGSERIAL PRIMARY KEY,
    email          TEXT NOT NULL,
    name           TEXT NOT NULL DEFAULT '',
    password_hash  TEXT NOT NULL,
    -- Akses penuh aktif selama premium_until > now(). Diperpanjang tiap pembayaran sukses.
    premium_until  TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_login_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX users_email_key ON users (lower(email));

CREATE TABLE sessions (
    token_hash  TEXT PRIMARY KEY,           -- sha256(token cookie), token asli tidak disimpan
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at  TIMESTAMPTZ NOT NULL,
    ip          TEXT NOT NULL DEFAULT '',
    user_agent  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_idx ON sessions (user_id);

-- Paket akses penuh. Ubah harga: `geomap plan:price daily 29000` (atau UPDATE langsung).
CREATE TABLE plans (
    code            TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    subtitle        TEXT NOT NULL DEFAULT '',
    price           BIGINT NOT NULL CHECK (price > 0),
    duration_hours  INT NOT NULL CHECK (duration_hours > 0),
    popular         BOOLEAN NOT NULL DEFAULT false,
    active          BOOLEAN NOT NULL DEFAULT true,
    sort            INT NOT NULL DEFAULT 0
);
INSERT INTO plans (code, name, subtitle, price, duration_hours, popular, sort) VALUES
    ('daily',   'Akses Harian (1 Hari)',     'Akses 24 Jam',  29000,  24,  false, 1),
    ('weekly',  'Akses Mingguan (7 Hari)',   'Akses 7 Hari',  99000,  168, true,  2),
    ('monthly', 'Akses Bulanan (28 Hari)',   'Akses 28 Hari', 249000, 672, false, 3);

CREATE TABLE orders (
    id                 BIGSERIAL PRIMARY KEY,
    user_id            BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    plan_code          TEXT NOT NULL REFERENCES plans(code),
    plan_name          TEXT NOT NULL,
    amount             BIGINT NOT NULL,
    duration_hours     INT NOT NULL,
    invoice_number     TEXT NOT NULL UNIQUE,
    status             TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','paid','expired','failed')),
    gateway_status     TEXT NOT NULL DEFAULT '',
    payment_channel    TEXT NOT NULL DEFAULT '',
    payment_url        TEXT NOT NULL DEFAULT '',
    expires_at         TIMESTAMPTZ NOT NULL,
    paid_at            TIMESTAMPTZ,
    last_checked_at    TIMESTAMPTZ,
    last_notification  JSONB,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX orders_user_idx ON orders (user_id, created_at DESC);
CREATE INDEX orders_pending_idx ON orders (created_at) WHERE status = 'pending';

-- Riwayat penambahan akses (dari order DOKU atau diberikan manual oleh admin lewat CLI).
CREATE TABLE access_grants (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    order_id    BIGINT UNIQUE REFERENCES orders(id),
    source      TEXT NOT NULL CHECK (source IN ('order','manual')),
    hours       INT NOT NULL,
    valid_from  TIMESTAMPTZ NOT NULL,
    valid_until TIMESTAMPTZ NOT NULL,
    note        TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Setiap unduhan (SHP/KML/GeoJSON/CSV). Kuota gratis = jumlah geom_hash berbeda per hari WIB,
-- jadi poligon yang sama boleh diunduh ulang dalam format lain tanpa memakai kuota lagi.
CREATE TABLE downloads (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    ip          TEXT NOT NULL DEFAULT '',
    day         DATE NOT NULL,
    geom_hash   TEXT NOT NULL,
    format      TEXT NOT NULL,
    area_m2     DOUBLE PRECISION NOT NULL,
    features    INT NOT NULL,
    premium     BOOLEAN NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX downloads_user_day_idx ON downloads (user_id, day);
CREATE INDEX downloads_ip_day_idx ON downloads (ip, day);
