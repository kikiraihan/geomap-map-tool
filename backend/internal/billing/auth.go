package billing

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

const (
	cookieName = "gmt_session"
	sessionTTL = 30 * 24 * time.Hour
)

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("geomap-tools-dummy"), bcrypt.DefaultCost)

type User struct {
	ID    int64
	Email string
	Name  string
}

type ctxKey struct{}

// UserFrom: user yang sedang login (nil bila tamu).
func UserFrom(ctx context.Context) *User {
	u, _ := ctx.Value(ctxKey{}).(*User)
	return u
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// Middleware membaca cookie sesi untuk request /api/*.
func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie(cookieName)
		if err == nil && c.Value != "" && len(c.Value) < 100 {
			var u User
			err := s.DB.QueryRowContext(r.Context(), `SELECT u.id, u.email, u.name FROM sessions s JOIN users u ON u.id=s.user_id
				WHERE s.token_hash=$1 AND s.expires_at > now() AND u.disabled_at IS NULL`, hashToken(c.Value)).Scan(&u.ID, &u.Email, &u.Name)
			if err == nil {
				r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, &u))
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Service) startSession(w http.ResponseWriter, r *http.Request, userID int64) error {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	ua := r.UserAgent()
	if len(ua) > 250 {
		ua = ua[:250]
	}
	if _, err := s.DB.ExecContext(r.Context(), `INSERT INTO sessions(token_hash, user_id, expires_at, ip, user_agent) VALUES($1,$2,$3,$4,$5)`,
		hashToken(tok), userID, s.now().Add(sessionTTL), s.ip(r), ua); err != nil {
		return err
	}
	s.DB.ExecContext(r.Context(), `UPDATE users SET last_login_at=now() WHERE id=$1`, userID)
	// Bersihkan sesi kedaluwarsa sesekali.
	s.DB.ExecContext(r.Context(), `DELETE FROM sessions WHERE expires_at < now() - interval '1 day'`)
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tok, Path: "/", HttpOnly: true, Secure: s.Cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode, MaxAge: int(sessionTTL.Seconds())})
	return nil
}

func normEmail(e string) (string, bool) {
	e = strings.ToLower(strings.TrimSpace(e))
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || len(e) > 200 || !strings.Contains(e[strings.LastIndex(e, "@")+1:], ".") {
		return "", false
	}
	return e, true
}

func (s *Service) register(w http.ResponseWriter, r *http.Request) error {
	if !s.loginLimit.allow("reg:"+s.ip(r), s.now()) {
		return errf(429, "too_many_requests", "Terlalu banyak percobaan. Coba lagi beberapa menit lagi.")
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Name     string `json:"name"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	email, ok := normEmail(req.Email)
	if !ok {
		return errf(422, "validation_failed", "Alamat email tidak valid.")
	}
	if len(req.Password) < 8 || len(req.Password) > 72 {
		return errf(422, "validation_failed", "Password minimal 8 karakter (maks 72).")
	}
	name := strings.TrimSpace(req.Name)
	if len([]rune(name)) > 80 {
		name = string([]rune(name)[:80])
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	var id int64
	err = s.DB.QueryRowContext(r.Context(), `INSERT INTO users(email, name, password_hash) VALUES($1,$2,$3) RETURNING id`,
		email, name, string(hash)).Scan(&id)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return errf(409, "email_taken", "Email sudah terdaftar. Silakan masuk.")
	}
	if err != nil {
		return err
	}
	if err := s.startSession(w, r, id); err != nil {
		return err
	}
	return s.me(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, &User{ID: id, Email: email, Name: name})))
}

func (s *Service) login(w http.ResponseWriter, r *http.Request) error {
	if !s.loginLimit.allow("login:"+s.ip(r), s.now()) {
		return errf(429, "too_many_requests", "Terlalu banyak percobaan masuk. Coba lagi beberapa menit lagi.")
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	var u User
	var hash string
	var disabled sql.NullTime
	err := s.DB.QueryRowContext(r.Context(), `SELECT id, email, name, password_hash, disabled_at FROM users WHERE lower(email)=$1`, email).
		Scan(&u.ID, &u.Email, &u.Name, &hash, &disabled)
	if errors.Is(err, sql.ErrNoRows) {
		bcrypt.CompareHashAndPassword(dummyHash, []byte(req.Password)) // waktu respons seragam (email tidak bisa ditebak)
		return errf(401, "invalid_credentials", "Email atau password salah.")
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		return errf(401, "invalid_credentials", "Email atau password salah.")
	}
	if disabled.Valid { // diblokir admin
		return errf(403, "account_disabled", "Akun ini dinonaktifkan. Hubungi admin GeoMap.")
	}
	if err := s.startSession(w, r, u.ID); err != nil {
		return err
	}
	return s.me(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, &u)))
}

func (s *Service) logout(w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(cookieName); err == nil {
		s.DB.ExecContext(r.Context(), `DELETE FROM sessions WHERE token_hash=$1`, hashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", HttpOnly: true, Secure: s.Cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode, MaxAge: -1})
	writeJSON(w, 200, map[string]any{"ok": true})
	return nil
}

// SetUserPassword: ganti password berdasarkan id (dashboard admin); semua sesi dihapus.
func SetUserPassword(ctx context.Context, db *sql.DB, userID int64, password string) error {
	if len(password) < 8 || len(password) > 72 {
		return errors.New("password minimal 8 karakter (maks 72)")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `UPDATE users SET password_hash=$2 WHERE id=$1`, userID, string(hash)); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=$1`, userID)
	return err
}

// SetPassword dipakai CLI admin (`geomap user:password`) — belum ada reset lewat email.
func SetPassword(ctx context.Context, db *sql.DB, email, password string) error {
	if len(password) < 8 || len(password) > 72 {
		return errors.New("password minimal 8 karakter (maks 72)")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	res, err := db.ExecContext(ctx, `UPDATE users SET password_hash=$2 WHERE lower(email)=lower($1)`, strings.TrimSpace(email), string(hash))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("user tidak ditemukan")
	}
	_, err = db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=(SELECT id FROM users WHERE lower(email)=lower($1))`, strings.TrimSpace(email))
	return err
}

func itoa(n int) string { return strconv.Itoa(n) }

// fmtNum: 100 → "100", 1500 → "1.500" (pemisah ribuan Indonesia).
func fmtNum(f float64) string {
	s := strconv.FormatInt(int64(f), 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	return b.String()
}
