// Package admin: API dashboard admin (/admin) — pola sama dengan kikiraihan/pancar.
//
// Admin adalah akun terpisah dari pengguna (tabel admins) dengan sesi sendiri (cookie
// gmt_admin, Path=/api/admin, SameSite=Strict). Peran berjenjang:
//
//	support    (1) lihat semua data, catatan/blokir pengguna, reset password, paksa keluar
//	finance    (2) + beri/ubah/cabut akses penuh, cek status order DOKU, ubah paket & harga
//	superadmin (3) + pengaturan aplikasi, kelola akun admin
//
// Setiap perubahan dicatat di audit_events.
package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/billing"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/clientip"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/config"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/settings"
)

const (
	cookieName = "gmt_admin"
	cookiePath = "/api/admin"
	sessionTTL = 12 * time.Hour
	perPage    = 50
)

var Roles = map[string]int{"support": 1, "finance": 2, "superadmin": 3}

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("geomap-admin-dummy"), bcrypt.DefaultCost)

type Admin struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
	Role  string `json:"role"`
}

func (a *Admin) can(role string) bool { return Roles[a.Role] >= Roles[role] }

type ctxKey struct{}

func adminFrom(ctx context.Context) *Admin {
	a, _ := ctx.Value(ctxKey{}).(*Admin)
	return a
}

type Service struct {
	DB       *sql.DB
	Cfg      config.Config
	Billing  *billing.Service
	Settings *settings.Store

	mu    sync.Mutex
	tries map[string][]time.Time
}

func New(db *sql.DB, cfg config.Config, bill *billing.Service) *Service {
	return &Service{DB: db, Cfg: cfg, Billing: bill, Settings: bill.Settings, tries: map[string][]time.Time{}}
}

type handler func(w http.ResponseWriter, r *http.Request, a *Admin) error

// Routes mendaftarkan semua endpoint /api/admin/*.
func (s *Service) Routes(mux *http.ServeMux) {
	view := func(h handler) http.HandlerFunc { return s.wrap("support", h) } // semua admin
	sup := view
	fin := func(h handler) http.HandlerFunc { return s.wrap("finance", h) }
	root := func(h handler) http.HandlerFunc { return s.wrap("superadmin", h) }

	mux.HandleFunc("POST /api/admin/auth/login", s.public(s.login))
	mux.HandleFunc("POST /api/admin/auth/logout", s.public(s.logout))
	mux.HandleFunc("GET /api/admin/auth/me", view(s.me))
	mux.HandleFunc("POST /api/admin/auth/password", view(s.changeOwnPassword))

	mux.HandleFunc("GET /api/admin/overview", view(s.overview))

	mux.HandleFunc("GET /api/admin/users", view(s.listUsers))
	mux.HandleFunc("GET /api/admin/users/{id}", view(s.getUser))
	mux.HandleFunc("PATCH /api/admin/users/{id}", sup(s.patchUser))
	mux.HandleFunc("POST /api/admin/users/{id}/disable", sup(s.disableUser))
	mux.HandleFunc("POST /api/admin/users/{id}/logout", sup(s.logoutUser))
	mux.HandleFunc("POST /api/admin/users/{id}/password", sup(s.userPassword))
	mux.HandleFunc("POST /api/admin/users/{id}/grant", fin(s.grantUser))
	mux.HandleFunc("POST /api/admin/users/{id}/access", fin(s.setUserAccess))

	mux.HandleFunc("GET /api/admin/orders", view(s.listOrders))
	mux.HandleFunc("POST /api/admin/orders/{id}/refresh", fin(s.refreshOrder))
	mux.HandleFunc("GET /api/admin/grants", view(s.listGrants))
	mux.HandleFunc("GET /api/admin/downloads", view(s.listDownloads))

	mux.HandleFunc("GET /api/admin/plans", view(s.listPlans))
	mux.HandleFunc("POST /api/admin/plans", fin(s.createPlan))
	mux.HandleFunc("PUT /api/admin/plans/{code}", fin(s.updatePlan))

	mux.HandleFunc("GET /api/admin/settings", view(s.getSettings))
	mux.HandleFunc("PUT /api/admin/settings", root(s.putSettings))

	mux.HandleFunc("GET /api/admin/admins", root(s.listAdmins))
	mux.HandleFunc("POST /api/admin/admins", root(s.createAdmin))
	mux.HandleFunc("PATCH /api/admin/admins/{id}", root(s.patchAdmin))

	mux.HandleFunc("GET /api/admin/audit", view(s.listAudit))
}

// ---------------- helper HTTP ----------------

type httpErr struct {
	status int
	code   string
	msg    string
}

func (e *httpErr) Error() string { return e.msg }

func errf(status int, code, msg string) error { return &httpErr{status, code, msg} }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Service) fail(w http.ResponseWriter, r *http.Request, err error) {
	var he *httpErr
	if errors.As(err, &he) {
		writeJSON(w, he.status, map[string]any{"error": he.msg, "code": he.code})
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, 404, map[string]any{"error": "Data tidak ditemukan.", "code": "not_found"})
		return
	}
	slog.Error("admin", "path", r.URL.Path, "err", err)
	writeJSON(w, 500, map[string]any{"error": "Terjadi kesalahan server.", "code": "server_error"})
}

func (s *Service) public(fn func(w http.ResponseWriter, r *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			s.fail(w, r, err)
		}
	}
}

// wrap: wajib login admin dengan peran minimal role.
func (s *Service) wrap(role string, h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, err := s.session(r)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if a == nil {
			s.fail(w, r, errf(401, "unauthenticated", "Sesi admin berakhir. Silakan masuk lagi."))
			return
		}
		if !a.can(role) {
			s.fail(w, r, errf(403, "forbidden", "Peran Anda ("+a.Role+") tidak boleh melakukan ini."))
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, a))
		if err := h(w, r, a); err != nil {
			s.fail(w, r, err)
		}
	}
}

// decode: body JSON wajib application/json (form lintas situs tidak bisa mengirimnya).
func decode(r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return errf(415, "invalid_request", "Content-Type harus application/json")
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errf(400, "invalid_request", "Data permintaan tidak valid.")
	}
	return nil
}

func (s *Service) ip(r *http.Request) string { return clientip.Get(r, s.Cfg.TrustProxy) }

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errf(404, "not_found", "Data tidak ditemukan.")
	}
	return id, nil
}

func page(r *http.Request) int {
	p, _ := strconv.Atoi(r.URL.Query().Get("page"))
	return max(p, 1)
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// rows: hasil query sebagai []map (kolom jsonb → JSON mentah). Jumlah (sum) di-cast ::bigint di SQL.
func (s *Service) rows(ctx context.Context, q string, args ...any) ([]map[string]any, error) {
	rs, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	cols, err := rs.ColumnTypes()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rs.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := make(map[string]any, len(cols))
		for i, c := range cols {
			v := vals[i]
			switch t := v.(type) {
			case []byte:
				if strings.HasPrefix(c.DatabaseTypeName(), "JSON") {
					v = json.RawMessage(t)
				} else {
					v = string(t)
				}
			case string:
				if strings.HasPrefix(c.DatabaseTypeName(), "JSON") {
					v = json.RawMessage(t)
				}
			}
			m[c.Name()] = v
		}
		out = append(out, m)
	}
	return out, rs.Err()
}

func (s *Service) one(ctx context.Context, q string, args ...any) (map[string]any, error) {
	rs, err := s.rows(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	if len(rs) == 0 {
		return nil, sql.ErrNoRows
	}
	return rs[0], nil
}

// paged menjalankan query daftar + hitung total; where/args dipakai keduanya.
func (s *Service) paged(w http.ResponseWriter, r *http.Request, sel, from, where, order string, args []any, extra map[string]any) error {
	p := page(r)
	var total int64
	if err := s.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM `+from+` WHERE `+where, args...).Scan(&total); err != nil {
		return err
	}
	n := len(args)
	q := `SELECT ` + sel + ` FROM ` + from + ` WHERE ` + where + ` ORDER BY ` + order +
		` LIMIT $` + strconv.Itoa(n+1) + ` OFFSET $` + strconv.Itoa(n+2)
	data, err := s.rows(r.Context(), q, append(args, perPage, (p-1)*perPage)...)
	if err != nil {
		return err
	}
	out := map[string]any{"data": data, "total": total, "page": p, "per_page": perPage}
	for k, v := range extra {
		out[k] = v
	}
	writeJSON(w, 200, out)
	return nil
}

// cond: pembangun WHERE sederhana dengan placeholder bernomor.
type cond struct {
	parts []string
	args  []any
}

func (c *cond) add(sqlPart string, vals ...any) {
	for _, v := range vals {
		c.args = append(c.args, v)
		sqlPart = strings.Replace(sqlPart, "?", "$"+strconv.Itoa(len(c.args)), 1)
	}
	c.parts = append(c.parts, sqlPart)
}

func (c *cond) where() string {
	if len(c.parts) == 0 {
		return "true"
	}
	return strings.Join(c.parts, " AND ")
}

// esc meloloskan karakter wildcard LIKE.
func esc(q string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(q))
}

func like(q string) string { return "%" + esc(q) + "%" }

// audit mencatat aksi admin (gagal dicatat tidak menggagalkan aksi).
func (s *Service) audit(r *http.Request, a *Admin, action, targetType string, targetID any, detail map[string]any) {
	if detail == nil {
		detail = map[string]any{}
	}
	b, _ := json.Marshal(detail)
	var id any
	email := ""
	if a != nil {
		id, email = a.ID, a.Email
	}
	tid := ""
	if targetID != nil {
		tid = toString(targetID)
	}
	if _, err := s.DB.ExecContext(context.WithoutCancel(r.Context()), `INSERT INTO audit_events(admin_id, admin_email, action, target_type, target_id, detail, ip)
		VALUES($1,$2,$3,$4,$5,$6,$7)`, id, email, action, targetType, tid, b, s.ip(r)); err != nil {
		slog.Error("audit", "action", action, "err", err)
	}
}

func toString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// ---------------- sesi & login admin ----------------

func (s *Service) session(r *http.Request) (*Admin, error) {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" || len(c.Value) > 100 {
		return nil, nil
	}
	var a Admin
	err = s.DB.QueryRowContext(r.Context(), `SELECT a.id, a.email, a.name, a.role FROM admin_sessions s JOIN admins a ON a.id=s.admin_id
		WHERE s.token_hash=$1 AND s.expires_at > now() AND a.disabled_at IS NULL`, hashToken(c.Value)).Scan(&a.ID, &a.Email, &a.Name, &a.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Service) allowLogin(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	h := s.tries[key][:0]
	for _, t := range s.tries[key] {
		if now.Sub(t) < 15*time.Minute {
			h = append(h, t)
		}
	}
	if len(s.tries) > 5000 {
		s.tries = map[string][]time.Time{}
	}
	if len(h) >= 8 {
		s.tries[key] = h
		return false
	}
	s.tries[key] = append(h, now)
	return true
}

func (s *Service) setCookie(w http.ResponseWriter, tok string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tok, Path: cookiePath, HttpOnly: true, Secure: s.Cfg.CookieSecure,
		SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}

func (s *Service) login(w http.ResponseWriter, r *http.Request) error {
	ip := s.ip(r)
	if !s.allowLogin(ip) {
		return errf(429, "too_many_requests", "Terlalu banyak percobaan. Coba lagi 15 menit lagi.")
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	var a Admin
	var hash string
	var disabled sql.NullTime
	err := s.DB.QueryRowContext(r.Context(), `SELECT id, email, name, role, password_hash, disabled_at FROM admins WHERE lower(email)=lower($1)`,
		strings.TrimSpace(req.Email)).Scan(&a.ID, &a.Email, &a.Name, &a.Role, &hash, &disabled)
	if errors.Is(err, sql.ErrNoRows) {
		bcrypt.CompareHashAndPassword(dummyHash, []byte(req.Password))
		return errf(401, "invalid_credentials", "Email atau password salah.")
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil || disabled.Valid {
		s.audit(r, nil, "admin.login_failed", "admin", a.ID, map[string]any{"email": a.Email})
		return errf(401, "invalid_credentials", "Email atau password salah.")
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	ua := r.UserAgent()
	if len(ua) > 250 {
		ua = ua[:250]
	}
	if _, err := s.DB.ExecContext(r.Context(), `INSERT INTO admin_sessions(token_hash, admin_id, expires_at, ip, user_agent) VALUES($1,$2,$3,$4,$5)`,
		hashToken(tok), a.ID, time.Now().Add(sessionTTL), ip, ua); err != nil {
		return err
	}
	s.DB.ExecContext(r.Context(), `UPDATE admins SET last_login_at=now() WHERE id=$1`, a.ID)
	s.DB.ExecContext(r.Context(), `DELETE FROM admin_sessions WHERE expires_at < now()`)
	s.setCookie(w, tok, int(sessionTTL.Seconds()))
	s.audit(r, &a, "admin.login", "admin", a.ID, nil)
	writeJSON(w, 200, map[string]any{"admin": a})
	return nil
}

func (s *Service) logout(w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(cookieName); err == nil {
		s.DB.ExecContext(r.Context(), `DELETE FROM admin_sessions WHERE token_hash=$1`, hashToken(c.Value))
	}
	s.setCookie(w, "", -1)
	writeJSON(w, 200, map[string]any{"ok": true})
	return nil
}

func (s *Service) me(w http.ResponseWriter, r *http.Request, a *Admin) error {
	writeJSON(w, 200, map[string]any{"admin": a})
	return nil
}

func (s *Service) changeOwnPassword(w http.ResponseWriter, r *http.Request, a *Admin) error {
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	var hash string
	if err := s.DB.QueryRowContext(r.Context(), `SELECT password_hash FROM admins WHERE id=$1`, a.ID).Scan(&hash); err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Current)) != nil {
		return errf(422, "validation_failed", "Password lama salah.")
	}
	if err := setAdminPassword(r.Context(), s.DB, a.ID, req.New); err != nil {
		return errf(422, "validation_failed", err.Error())
	}
	// Sesi lain admin ini diakhiri; sesi saat ini dibuat ulang.
	c, _ := r.Cookie(cookieName)
	s.DB.ExecContext(r.Context(), `DELETE FROM admin_sessions WHERE admin_id=$1 AND token_hash<>$2`, a.ID, hashToken(c.Value))
	s.audit(r, a, "admin.password_changed", "admin", a.ID, nil)
	writeJSON(w, 200, map[string]any{"ok": true})
	return nil
}

func setAdminPassword(ctx context.Context, db *sql.DB, id int64, password string) error {
	if len(password) < 10 || len(password) > 72 {
		return errors.New("password admin minimal 10 karakter (maks 72)")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `UPDATE admins SET password_hash=$2 WHERE id=$1`, id, string(h))
	return err
}

// CreateAdmin dipakai CLI `geomap admin:create EMAIL PASSWORD [peran]` (admin pertama).
// Bila email sudah ada: password & peran diperbarui dan akun diaktifkan lagi.
func CreateAdmin(ctx context.Context, db *sql.DB, email, password, role string) (bool, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if !strings.Contains(email, "@") || len(email) > 200 {
		return false, errors.New("email tidak valid")
	}
	if _, ok := Roles[role]; !ok {
		return false, errors.New("peran harus support | finance | superadmin")
	}
	if len(password) < 10 || len(password) > 72 {
		return false, errors.New("password admin minimal 10 karakter (maks 72)")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return false, err
	}
	var created bool
	err = db.QueryRowContext(ctx, `INSERT INTO admins(email, password_hash, role) VALUES($1,$2,$3)
		ON CONFLICT (lower(email)) DO UPDATE SET password_hash=EXCLUDED.password_hash, role=EXCLUDED.role, disabled_at=NULL
		RETURNING (xmax = 0)`, email, string(h), role).Scan(&created)
	if err != nil {
		return false, err
	}
	if !created {
		db.ExecContext(ctx, `DELETE FROM admin_sessions WHERE admin_id=(SELECT id FROM admins WHERE lower(email)=$1)`, email)
	}
	return created, nil
}
