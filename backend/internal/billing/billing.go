// Package billing: akun pengguna, sesi login, batas paket gratis (kuota unduhan & luas),
// dan pembelian Akses Penuh lewat DOKU Checkout (pola sama dengan kikiraihan/pancar).
//
// Aturan paket (bawaan dari .env, bisa diubah di dashboard admin → Pengaturan):
//   - Gratis      : FREE_DAILY_DOWNLOADS poligon berbeda per hari (WIB), luas total < FREE_MAX_AREA_M2.
//   - Akses Penuh : unduh sepuasnya, luas tanpa batas, selama users.premium_until > now().
//
// Semua unduhan (SHP/KML/GeoJSON/CSV, termasuk Konverter) melewati Consume — tidak ada
// jalur unduh di sisi browser yang bisa melewati batas ini.
package billing

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/api"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/clientip"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/config"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/payments/doku"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/settings"
)

// WIB: "per hari" dihitung menurut tanggal Waktu Indonesia Barat (tanpa DST).
var WIB = time.FixedZone("WIB", 7*3600)

type Service struct {
	DB   *sql.DB
	Cfg  config.Config
	Doku *doku.Client
	Now  func() time.Time
	// Settings: batas paket gratis & saklar pembayaran (dashboard admin menimpa .env).
	Settings *settings.Store

	loginLimit *limiter
}

func New(db *sql.DB, cfg config.Config) *Service {
	return &Service{
		DB:         db,
		Cfg:        cfg,
		Doku:       doku.New(cfg.DokuClientID, cfg.DokuSecretKey, cfg.DokuBaseURL()),
		Now:        time.Now,
		Settings:   settings.New(db, cfg),
		loginLimit: newLimiter(10, 10*time.Minute),
	}
}

func (s *Service) now() time.Time { return s.Now() }

// PaymentsEnabled: DOKU terkonfigurasi DAN tidak sedang ditutup admin.
func (s *Service) PaymentsEnabled() bool {
	return s.Doku.Configured() && s.Settings.Get().PaymentsEnabled
}

// Routes mendaftarkan endpoint akun & pembayaran.
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/me", s.handle(s.me))
	mux.HandleFunc("POST /api/auth/register", s.handle(s.register))
	mux.HandleFunc("POST /api/auth/login", s.handle(s.login))
	mux.HandleFunc("POST /api/auth/logout", s.handle(s.logout))
	mux.HandleFunc("GET /api/plans", s.handle(s.listPlans))
	mux.HandleFunc("GET /api/orders", s.handle(s.listOrders))
	mux.HandleFunc("POST /api/orders", s.handle(s.createOrder))
	mux.HandleFunc("POST /api/orders/{id}/refresh", s.handle(s.refreshOrder))
	mux.HandleFunc("POST "+dokuNotifyPath, s.dokuNotify)
}

// ---------------- helper HTTP ----------------

type httpErr struct {
	status int
	code   string
	msg    string
	extra  map[string]any
}

func (e *httpErr) Error() string { return e.msg }

func errf(status int, code, msg string) *httpErr {
	return &httpErr{status: status, code: code, msg: msg}
}

func (s *Service) handle(fn func(w http.ResponseWriter, r *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			var he *httpErr
			if errors.As(err, &he) {
				body := map[string]any{"error": he.msg, "code": he.code}
				for k, v := range he.extra {
					body[k] = v
				}
				writeJSON(w, he.status, body)
				return
			}
			slog.Error("billing", "path", r.URL.Path, "err", err)
			writeJSON(w, 500, map[string]any{"error": "Terjadi kesalahan server, coba lagi.", "code": "server_error"})
		}
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// decode membaca body JSON. Content-Type wajib application/json: form lintas situs tidak bisa
// mengirimnya tanpa preflight CORS (lapisan tambahan di atas cookie SameSite=Lax).
func decode(r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return errf(415, "invalid_request", "Content-Type harus application/json")
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errf(400, "invalid_request", "Data permintaan tidak valid.")
	}
	return nil
}

func (s *Service) ip(r *http.Request) string { return clientip.Get(r, s.Cfg.TrustProxy) }

// ---------------- konfigurasi publik & status akun ----------------

type Plan struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	Subtitle      string `json:"subtitle"`
	Price         int64  `json:"price"`
	DurationHours int    `json:"duration_hours"`
	Popular       bool   `json:"popular"`
}

func (s *Service) plans(ctx context.Context) ([]Plan, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT code, name, subtitle, price, duration_hours, popular FROM plans WHERE active ORDER BY sort, price`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Plan{}
	for rows.Next() {
		var p Plan
		if err := rows.Scan(&p.Code, &p.Name, &p.Subtitle, &p.Price, &p.DurationHours, &p.Popular); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) listPlans(w http.ResponseWriter, r *http.Request) error {
	ps, err := s.plans(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"data": ps, "payments_enabled": s.PaymentsEnabled(), "free": s.freeLimits()})
	return nil
}

func (s *Service) freeLimits() map[string]any {
	v := s.Settings.Get()
	return map[string]any{"daily_downloads": v.FreeDailyDownloads, "max_area_m2": v.FreeMaxAreaM2}
}

func (s *Service) today() time.Time {
	y, m, d := s.now().In(WIB).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (s *Service) me(w http.ResponseWriter, r *http.Request) error {
	u := UserFrom(r.Context())
	out := map[string]any{"user": nil, "free": s.freeLimits(), "payments_enabled": s.PaymentsEnabled()}
	if u == nil {
		out["plan"] = map[string]any{"premium": false}
		writeJSON(w, 200, out)
		return nil
	}
	var until sql.NullTime
	if err := s.DB.QueryRowContext(r.Context(), `SELECT premium_until FROM users WHERE id=$1`, u.ID).Scan(&until); err != nil {
		return err
	}
	premium := until.Valid && until.Time.After(s.now())
	var used int
	s.DB.QueryRowContext(r.Context(), `SELECT count(DISTINCT geom_hash) FROM downloads WHERE user_id=$1 AND day=$2 AND NOT premium`,
		u.ID, s.today()).Scan(&used)
	out["user"] = map[string]any{"id": u.ID, "email": u.Email, "name": u.Name}
	plan := map[string]any{"premium": premium, "premium_until": nil}
	if until.Valid {
		plan["premium_until"] = until.Time
	}
	out["plan"] = plan
	out["usage"] = map[string]any{"downloads_today": used, "downloads_left": max(s.Settings.Get().FreeDailyDownloads-used, 0)}
	writeJSON(w, 200, out)
	return nil
}

// ---------------- Gate unduhan ----------------

var _ api.Gate = (*Service)(nil)

// Consume memeriksa paket pengguna lalu mencatat unduhan dalam satu transaksi. Baris user
// dikunci (FOR UPDATE) supaya dua unduhan bersamaan tidak sama-sama lolos kuota gratis.
func (s *Service) Consume(r *http.Request, d api.DownloadInfo) (func(), error) {
	ctx := r.Context()
	u := UserFrom(ctx)
	if u == nil {
		return nil, &api.GateError{Status: 401, Code: "login_required",
			Message: "Masuk atau daftar akun gratis dulu untuk mengunduh.", Extra: map[string]any{"free": s.freeLimits()}}
	}
	ip := s.ip(r)
	day := s.today()
	var id int64
	err := inTx(ctx, s.DB, func(tx *sql.Tx) error {
		var until sql.NullTime
		if err := tx.QueryRowContext(ctx, `SELECT premium_until FROM users WHERE id=$1 FOR UPDATE`, u.ID).Scan(&until); err != nil {
			return err
		}
		premium := until.Valid && until.Time.After(s.now())
		if !premium {
			if err := s.checkFree(ctx, tx, u.ID, ip, day, d); err != nil {
				return err
			}
		}
		return tx.QueryRowContext(ctx, `INSERT INTO downloads(user_id, ip, day, geom_hash, format, area_m2, features, premium)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, u.ID, ip, day, d.Hash, d.Format, d.AreaM2, d.Features, premium).Scan(&id)
	})
	if err != nil {
		return nil, err
	}
	return func() {
		s.DB.ExecContext(context.WithoutCancel(ctx), `DELETE FROM downloads WHERE id=$1`, id)
	}, nil
}

func (s *Service) upgrade(code, msg string, extra map[string]any) error {
	if extra == nil {
		extra = map[string]any{}
	}
	extra["free"] = s.freeLimits()
	extra["reason"] = code
	return &api.GateError{Status: 402, Code: "upgrade_required", Message: msg, Extra: extra}
}

func (s *Service) checkFree(ctx context.Context, tx *sql.Tx, userID int64, ip string, day time.Time, d api.DownloadInfo) error {
	lim := s.Settings.Get()
	maxArea := lim.FreeMaxAreaM2
	if d.AreaM2 >= maxArea {
		return s.upgrade("area_limit",
			"Luas polygon Anda melebihi batas paket Gratis (maksimal luas < "+fmtNum(maxArea)+" m²). Buka AKSES PENUH untuk download polygon tanpa batas luas.",
			map[string]any{"area_m2": d.AreaM2, "max_area_m2": maxArea})
	}
	// Poligon yang sama sudah diunduh hari ini → format lain tidak memakai kuota lagi.
	var again bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM downloads WHERE user_id=$1 AND day=$2 AND geom_hash=$3)`,
		userID, day, d.Hash).Scan(&again); err != nil {
		return err
	}
	if again {
		return nil
	}
	limit := lim.FreeDailyDownloads
	var used int
	if err := tx.QueryRowContext(ctx, `SELECT count(DISTINCT geom_hash) FROM downloads WHERE user_id=$1 AND day=$2 AND NOT premium`,
		userID, day).Scan(&used); err != nil {
		return err
	}
	msg := "Batas paket Gratis " + itoa(limit) + "x download per hari sudah terpakai. Buka AKSES PENUH untuk download sepuasnya, atau coba lagi besok."
	if used >= limit {
		return s.upgrade("daily_quota", msg, map[string]any{"downloads_today": used, "limit": limit})
	}
	// Batas per IP: mencegah satu perangkat membuat banyak akun gratis.
	if ip != "" && lim.FreeDailyDownloadsPerIP > 0 {
		var ipUsed int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT DISTINCT user_id, geom_hash FROM downloads
			WHERE ip=$1 AND day=$2 AND NOT premium) t`, ip, day).Scan(&ipUsed); err != nil {
			return err
		}
		if ipUsed >= lim.FreeDailyDownloadsPerIP {
			return s.upgrade("daily_quota_ip", msg, map[string]any{"limit": limit})
		}
	}
	return nil
}

func inTx(ctx context.Context, db *sql.DB, fn func(tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// ---------------- rate limit sederhana (login/daftar) ----------------

type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, hits: map[string][]time.Time{}}
}

func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cut := now.Add(-l.window)
	h := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if t.After(cut) {
			h = append(h, t)
		}
	}
	if len(l.hits) > 10000 { // batasi memori
		l.hits = map[string][]time.Time{}
	}
	if len(h) >= l.max {
		l.hits[key] = h
		return false
	}
	l.hits[key] = append(h, now)
	return true
}
