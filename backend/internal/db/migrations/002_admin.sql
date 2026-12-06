-- Dashboard admin (/admin): akun admin terpisah dari pengguna, sesi admin, jejak audit,
-- pengaturan yang bisa diubah tanpa deploy, serta kolom blokir/catatan pengguna.

CREATE TABLE admins (
    id             BIGSERIAL PRIMARY KEY,
    email          TEXT NOT NULL,
    name           TEXT NOT NULL DEFAULT '',
    password_hash  TEXT NOT NULL,
    -- support: lihat data, blokir/catatan pengguna, reset password
    -- finance: + beri/ubah akses, cek order, ubah paket & harga
    -- superadmin: + pengaturan aplikasi & kelola admin
    role           TEXT NOT NULL DEFAULT 'support' CHECK (role IN ('support','finance','superadmin')),
    disabled_at    TIMESTAMPTZ,
    last_login_at  TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX admins_email_key ON admins (lower(email));

CREATE TABLE admin_sessions (
    token_hash  TEXT PRIMARY KEY,
    admin_id    BIGINT NOT NULL REFERENCES admins(id) ON DELETE CASCADE,
    expires_at  TIMESTAMPTZ NOT NULL,
    ip          TEXT NOT NULL DEFAULT '',
    user_agent  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX admin_sessions_admin_idx ON admin_sessions (admin_id);

CREATE TABLE audit_events (
    id           BIGSERIAL PRIMARY KEY,
    admin_id     BIGINT REFERENCES admins(id) ON DELETE SET NULL,
    admin_email  TEXT NOT NULL DEFAULT '',
    action       TEXT NOT NULL,
    target_type  TEXT NOT NULL DEFAULT '',
    target_id    TEXT NOT NULL DEFAULT '',
    detail       JSONB NOT NULL DEFAULT '{}',
    ip           TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX audit_events_created_idx ON audit_events (created_at DESC);

-- Nilai di sini menimpa .env (lihat internal/settings). Hapus baris = kembali ke .env.
CREATE TABLE app_settings (
    key         TEXT PRIMARY KEY,
    value       JSONB NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  BIGINT REFERENCES admins(id) ON DELETE SET NULL
);

ALTER TABLE users ADD COLUMN disabled_at TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN note TEXT NOT NULL DEFAULT '';
CREATE INDEX users_created_idx ON users (created_at DESC);

-- 'adjust' = akses diubah/dicabut admin (hours bisa negatif).
ALTER TABLE access_grants DROP CONSTRAINT access_grants_source_check;
ALTER TABLE access_grants ADD CONSTRAINT access_grants_source_check CHECK (source IN ('order','manual','adjust'));
ALTER TABLE access_grants ADD COLUMN admin_id BIGINT REFERENCES admins(id) ON DELETE SET NULL;
CREATE INDEX access_grants_created_idx ON access_grants (created_at DESC);

CREATE INDEX downloads_created_idx ON downloads (created_at DESC);
CREATE INDEX orders_created_idx ON orders (created_at DESC);
