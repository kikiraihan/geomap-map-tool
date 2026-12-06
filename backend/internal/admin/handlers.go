package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/billing"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/settings"
)

// Tanggal WIB (UTC+7, tanpa DST) untuk kolom timestamptz.
const wibDate = `((%s AT TIME ZONE 'UTC') + interval '7 hours')::date`

func wib(col string) string { return strings.Replace(wibDate, "%s", col, 1) }

const todayWIB = `((now() AT TIME ZONE 'UTC') + interval '7 hours')::date`

// ---------------- ringkasan ----------------

func (s *Service) overview(w http.ResponseWriter, r *http.Request, a *Admin) error {
	ctx := r.Context()
	stats, err := s.one(ctx, `SELECT
		(SELECT count(*) FROM users) AS users_total,
		(SELECT count(*) FROM users WHERE `+wib("created_at")+` = `+todayWIB+`) AS users_today,
		(SELECT count(*) FROM users WHERE created_at > now() - interval '7 days') AS users_7d,
		(SELECT count(*) FROM users WHERE premium_until > now()) AS premium_active,
		(SELECT count(*) FROM users WHERE disabled_at IS NOT NULL) AS users_disabled,
		(SELECT COALESCE(sum(amount),0)::bigint FROM orders WHERE status='paid' AND `+wib("paid_at")+` = `+todayWIB+`) AS revenue_today,
		(SELECT COALESCE(sum(amount),0)::bigint FROM orders WHERE status='paid' AND paid_at > now() - interval '7 days') AS revenue_7d,
		(SELECT COALESCE(sum(amount),0)::bigint FROM orders WHERE status='paid' AND paid_at > now() - interval '30 days') AS revenue_30d,
		(SELECT COALESCE(sum(amount),0)::bigint FROM orders WHERE status='paid') AS revenue_total,
		(SELECT count(*) FROM orders WHERE status='paid' AND paid_at > now() - interval '30 days') AS orders_paid_30d,
		(SELECT count(*) FROM orders WHERE status='pending') AS orders_pending,
		(SELECT count(*) FROM downloads WHERE day = `+todayWIB+`) AS downloads_today,
		(SELECT count(*) FROM downloads WHERE day = `+todayWIB+` AND premium) AS downloads_today_premium,
		(SELECT count(*) FROM downloads WHERE created_at > now() - interval '7 days') AS downloads_7d`)
	if err != nil {
		return err
	}
	series, err := s.rows(ctx, `WITH d AS (SELECT generate_series(`+todayWIB+` - 13, `+todayWIB+`, interval '1 day')::date AS day)
		SELECT d.day,
			(SELECT count(*) FROM users u WHERE `+wib("u.created_at")+` = d.day) AS signups,
			(SELECT count(*) FROM downloads x WHERE x.day = d.day) AS downloads,
			(SELECT COALESCE(sum(amount),0)::bigint FROM orders o WHERE o.status='paid' AND `+wib("o.paid_at")+` = d.day) AS revenue
		FROM d ORDER BY d.day`)
	if err != nil {
		return err
	}
	recent, err := s.rows(ctx, `SELECT o.id, o.plan_name, o.amount, o.paid_at, o.payment_channel, u.id AS user_id, u.email
		FROM orders o JOIN users u ON u.id=o.user_id WHERE o.status='paid' ORDER BY o.paid_at DESC LIMIT 8`)
	if err != nil {
		return err
	}
	newUsers, err := s.rows(ctx, `SELECT id, email, name, created_at, premium_until FROM users ORDER BY created_at DESC LIMIT 8`)
	if err != nil {
		return err
	}
	v := s.Settings.Get()
	var warnings []string
	if !s.Billing.Doku.Configured() {
		warnings = append(warnings, "DOKU_CLIENT_ID / DOKU_SECRET_KEY belum diisi di .env — pembelian Akses Penuh nonaktif.")
	} else if !v.PaymentsEnabled {
		warnings = append(warnings, "Pembelian sedang DITUTUP di Pengaturan.")
	}
	if v.ParcelSourceURL == "" {
		warnings = append(warnings, "Sumber batas persil (magnet) belum diatur.")
	}
	var admins int
	s.DB.QueryRowContext(ctx, `SELECT count(*) FROM admins WHERE role='superadmin' AND disabled_at IS NULL`).Scan(&admins)
	writeJSON(w, 200, map[string]any{"stats": stats, "series": series, "recent_orders": recent, "new_users": newUsers,
		"warnings": warnings, "doku_env": s.Cfg.DokuEnv, "env": s.Cfg.Env})
	return nil
}

// ---------------- pengguna ----------------

func (s *Service) listUsers(w http.ResponseWriter, r *http.Request, a *Admin) error {
	q := r.URL.Query()
	var c cond
	if t := strings.TrimSpace(q.Get("q")); t != "" {
		c.add(`(u.email ILIKE ? OR u.name ILIKE ? OR u.note ILIKE ?)`, like(t), like(t), like(t))
	}
	switch q.Get("status") {
	case "premium":
		c.add(`u.premium_until > now()`)
	case "free":
		c.add(`(u.premium_until IS NULL OR u.premium_until <= now()) AND u.disabled_at IS NULL`)
	case "disabled":
		c.add(`u.disabled_at IS NOT NULL`)
	}
	order := `u.created_at DESC`
	switch q.Get("sort") {
	case "last_login":
		order = `u.last_login_at DESC NULLS LAST`
	case "premium_until":
		order = `u.premium_until DESC NULLS LAST`
	}
	return s.paged(w, r, `u.id, u.email, u.name, u.note, u.premium_until, u.disabled_at, u.created_at, u.last_login_at,
		(u.premium_until IS NOT NULL AND u.premium_until > now()) AS premium,
		(SELECT count(*) FROM downloads d WHERE d.user_id=u.id) AS downloads,
		(SELECT COALESCE(sum(amount),0)::bigint FROM orders o WHERE o.user_id=u.id AND o.status='paid') AS spent`,
		`users u`, c.where(), order, c.args, nil)
}

func (s *Service) getUser(w http.ResponseWriter, r *http.Request, a *Admin) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	u, err := s.one(ctx, `SELECT id, email, name, note, premium_until, disabled_at, created_at, last_login_at,
		(premium_until IS NOT NULL AND premium_until > now()) AS premium,
		(SELECT count(*) FROM sessions WHERE user_id=users.id AND expires_at > now()) AS sessions,
		(SELECT count(DISTINCT geom_hash) FROM downloads WHERE user_id=users.id AND day=`+todayWIB+` AND NOT premium) AS free_used_today
		FROM users WHERE id=$1`, id)
	if err != nil {
		return err
	}
	orders, err := s.rows(ctx, `SELECT id, plan_name, amount, invoice_number, status, gateway_status, payment_channel, created_at, paid_at
		FROM orders WHERE user_id=$1 ORDER BY created_at DESC LIMIT 50`, id)
	if err != nil {
		return err
	}
	grants, err := s.rows(ctx, `SELECT g.id, g.source, g.hours, g.valid_from, g.valid_until, g.note, g.order_id, g.created_at, a.email AS admin_email
		FROM access_grants g LEFT JOIN admins a ON a.id=g.admin_id WHERE g.user_id=$1 ORDER BY g.created_at DESC LIMIT 50`, id)
	if err != nil {
		return err
	}
	downloads, err := s.rows(ctx, `SELECT id, format, area_m2, features, premium, ip, created_at FROM downloads
		WHERE user_id=$1 ORDER BY created_at DESC LIMIT 50`, id)
	if err != nil {
		return err
	}
	audit, err := s.rows(ctx, `SELECT id, admin_email, action, detail, created_at FROM audit_events
		WHERE target_type='user' AND target_id=$1 ORDER BY created_at DESC LIMIT 30`, toString(id))
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"user": u, "orders": orders, "grants": grants, "downloads": downloads, "audit": audit,
		"free": map[string]any{"daily_downloads": s.Settings.Get().FreeDailyDownloads}})
	return nil
}

func (s *Service) userEmail(r *http.Request, id int64) (string, error) {
	var email string
	err := s.DB.QueryRowContext(r.Context(), `SELECT email FROM users WHERE id=$1`, id).Scan(&email)
	return email, err
}

func (s *Service) patchUser(w http.ResponseWriter, r *http.Request, a *Admin) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var req struct {
		Name *string `json:"name"`
		Note *string `json:"note"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	detail := map[string]any{}
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		if len([]rune(n)) > 80 {
			return errf(422, "validation_failed", "Nama maksimal 80 karakter.")
		}
		if _, err := s.DB.ExecContext(r.Context(), `UPDATE users SET name=$2 WHERE id=$1`, id, n); err != nil {
			return err
		}
		detail["name"] = n
	}
	if req.Note != nil {
		n := strings.TrimSpace(*req.Note)
		if len([]rune(n)) > 1000 {
			return errf(422, "validation_failed", "Catatan maksimal 1000 karakter.")
		}
		if _, err := s.DB.ExecContext(r.Context(), `UPDATE users SET note=$2 WHERE id=$1`, id, n); err != nil {
			return err
		}
		detail["note"] = n
	}
	s.audit(r, a, "user.updated", "user", id, detail)
	return s.getUser(w, r, a)
}

func (s *Service) disableUser(w http.ResponseWriter, r *http.Request, a *Admin) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var req struct {
		Disabled bool   `json:"disabled"`
		Reason   string `json:"reason"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	res, err := s.DB.ExecContext(r.Context(), `UPDATE users SET disabled_at = CASE WHEN $2 THEN COALESCE(disabled_at, now()) ELSE NULL END WHERE id=$1`, id, req.Disabled)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if req.Disabled {
		s.DB.ExecContext(r.Context(), `DELETE FROM sessions WHERE user_id=$1`, id)
	}
	action := "user.enabled"
	if req.Disabled {
		action = "user.disabled"
	}
	s.audit(r, a, action, "user", id, map[string]any{"reason": strings.TrimSpace(req.Reason)})
	return s.getUser(w, r, a)
}

func (s *Service) logoutUser(w http.ResponseWriter, r *http.Request, a *Admin) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(r.Context(), `DELETE FROM sessions WHERE user_id=$1`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	s.audit(r, a, "user.sessions_revoked", "user", id, map[string]any{"sessions": n})
	return s.getUser(w, r, a)
}

func (s *Service) userPassword(w http.ResponseWriter, r *http.Request, a *Admin) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	if _, err := s.userEmail(r, id); err != nil {
		return err
	}
	if err := billing.SetUserPassword(r.Context(), s.DB, id, req.Password); err != nil {
		return errf(422, "validation_failed", err.Error())
	}
	s.audit(r, a, "user.password_reset", "user", id, nil)
	return s.getUser(w, r, a)
}

func (s *Service) grantUser(w http.ResponseWriter, r *http.Request, a *Admin) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var req struct {
		Hours int    `json:"hours"`
		Note  string `json:"note"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	note := strings.TrimSpace(req.Note)
	if note == "" {
		return errf(422, "validation_failed", "Isi catatan/alasan (mis. transfer BCA 12/12, kompensasi).")
	}
	if _, err := s.userEmail(r, id); err != nil {
		return err
	}
	until, err := billing.GrantUser(r.Context(), s.DB, id, req.Hours, note, a.ID)
	if err != nil {
		return errf(422, "validation_failed", err.Error())
	}
	s.audit(r, a, "user.access_granted", "user", id, map[string]any{"hours": req.Hours, "note": note, "until": until})
	return s.getUser(w, r, a)
}

func (s *Service) setUserAccess(w http.ResponseWriter, r *http.Request, a *Admin) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var req struct {
		Until *time.Time `json:"until"` // null = cabut akses penuh
		Note  string     `json:"note"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	note := strings.TrimSpace(req.Note)
	if note == "" {
		return errf(422, "validation_failed", "Isi catatan/alasan perubahan akses.")
	}
	if req.Until != nil && req.Until.After(time.Now().AddDate(5, 0, 0)) {
		return errf(422, "validation_failed", "Tanggal terlalu jauh (maks 5 tahun).")
	}
	if _, err := s.userEmail(r, id); err != nil {
		return err
	}
	if err := billing.SetAccessUntil(r.Context(), s.DB, id, req.Until, note, a.ID); err != nil {
		return err
	}
	action := "user.access_set"
	if req.Until == nil || req.Until.Before(time.Now()) {
		action = "user.access_revoked"
	}
	s.audit(r, a, action, "user", id, map[string]any{"until": req.Until, "note": note})
	return s.getUser(w, r, a)
}

// ---------------- order, riwayat akses, unduhan ----------------

func (s *Service) listOrders(w http.ResponseWriter, r *http.Request, a *Admin) error {
	q := r.URL.Query()
	var c cond
	if st := q.Get("status"); st != "" {
		c.add(`o.status = ?`, st)
	}
	if t := strings.TrimSpace(q.Get("q")); t != "" {
		c.add(`(o.invoice_number ILIKE ? OR u.email ILIKE ?)`, like(t), like(t))
	}
	if uid := q.Get("user_id"); uid != "" {
		c.add(`o.user_id::text = ?`, uid)
	}
	sum, err := s.one(r.Context(), `SELECT count(*) FILTER (WHERE o.status='paid') AS paid,
		COALESCE(sum(o.amount) FILTER (WHERE o.status='paid'),0)::bigint AS paid_amount,
		count(*) FILTER (WHERE o.status='pending') AS pending
		FROM orders o JOIN users u ON u.id=o.user_id WHERE `+c.where(), c.args...)
	if err != nil {
		return err
	}
	return s.paged(w, r, `o.id, o.plan_code, o.plan_name, o.amount, o.duration_hours, o.invoice_number, o.status, o.gateway_status,
		o.payment_channel, o.expires_at, o.paid_at, o.last_checked_at, o.created_at, u.id AS user_id, u.email`,
		`orders o JOIN users u ON u.id=o.user_id`, c.where(), `o.created_at DESC`, c.args, map[string]any{"summary": sum})
}

func (s *Service) refreshOrder(w http.ResponseWriter, r *http.Request, a *Admin) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	before, err := s.one(r.Context(), `SELECT status FROM orders WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if !s.Billing.Doku.Configured() {
		return errf(503, "payment_unavailable", "DOKU belum dikonfigurasi di .env.")
	}
	msg := ""
	if err := s.Billing.ReconcileOrder(r.Context(), id); err != nil {
		slog.Warn("admin cek order", "id", id, "err", err)
		msg = "DOKU: " + err.Error()
	}
	after, err := s.one(r.Context(), `SELECT o.id, o.status, o.gateway_status, o.payment_channel, o.paid_at, o.last_checked_at
		FROM orders o WHERE o.id=$1`, id)
	if err != nil {
		return err
	}
	s.audit(r, a, "order.checked", "order", id, map[string]any{"before": before["status"], "after": after["status"], "error": msg})
	writeJSON(w, 200, map[string]any{"order": after, "message": msg})
	return nil
}

func (s *Service) listGrants(w http.ResponseWriter, r *http.Request, a *Admin) error {
	q := r.URL.Query()
	var c cond
	if src := q.Get("source"); src != "" {
		c.add(`g.source = ?`, src)
	}
	if t := strings.TrimSpace(q.Get("q")); t != "" {
		c.add(`(u.email ILIKE ? OR g.note ILIKE ?)`, like(t), like(t))
	}
	return s.paged(w, r, `g.id, g.source, g.hours, g.valid_from, g.valid_until, g.note, g.order_id, g.created_at,
		u.id AS user_id, u.email, ad.email AS admin_email`,
		`access_grants g JOIN users u ON u.id=g.user_id LEFT JOIN admins ad ON ad.id=g.admin_id`,
		c.where(), `g.created_at DESC`, c.args, nil)
}

func (s *Service) listDownloads(w http.ResponseWriter, r *http.Request, a *Admin) error {
	q := r.URL.Query()
	var c cond
	if t := strings.TrimSpace(q.Get("q")); t != "" {
		c.add(`(u.email ILIKE ? OR d.ip ILIKE ?)`, like(t), like(t))
	}
	switch q.Get("plan") {
	case "premium":
		c.add(`d.premium`)
	case "free":
		c.add(`NOT d.premium`)
	}
	if f := q.Get("format"); f != "" {
		c.add(`d.format = ?`, f)
	}
	stats, err := s.rows(r.Context(), `SELECT format, count(*) AS total,
		count(*) FILTER (WHERE day = `+todayWIB+`) AS today,
		count(*) FILTER (WHERE premium) AS premium
		FROM downloads WHERE created_at > now() - interval '30 days' GROUP BY format ORDER BY total DESC`)
	if err != nil {
		return err
	}
	return s.paged(w, r, `d.id, d.day, d.format, d.area_m2, d.features, d.premium, d.ip, d.created_at, u.id AS user_id, u.email`,
		`downloads d JOIN users u ON u.id=d.user_id`, c.where(), `d.created_at DESC`, c.args, map[string]any{"formats_30d": stats})
}

// ---------------- paket & harga ----------------

func (s *Service) listPlans(w http.ResponseWriter, r *http.Request, a *Admin) error {
	data, err := s.rows(r.Context(), `SELECT p.code, p.name, p.subtitle, p.price, p.duration_hours, p.popular, p.active, p.sort,
		(SELECT count(*) FROM orders o WHERE o.plan_code=p.code AND o.status='paid') AS sold,
		(SELECT COALESCE(sum(amount),0)::bigint FROM orders o WHERE o.plan_code=p.code AND o.status='paid') AS revenue
		FROM plans p ORDER BY p.sort, p.price`)
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"data": data})
	return nil
}

type planReq struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	Subtitle      string `json:"subtitle"`
	Price         int64  `json:"price"`
	DurationHours int    `json:"duration_hours"`
	Popular       bool   `json:"popular"`
	Active        bool   `json:"active"`
	Sort          int    `json:"sort"`
}

var planCode = regexp.MustCompile(`^[a-z0-9_-]{2,30}$`)

func (p *planReq) validate() error {
	p.Name, p.Subtitle = strings.TrimSpace(p.Name), strings.TrimSpace(p.Subtitle)
	switch {
	case p.Name == "" || len([]rune(p.Name)) > 80:
		return errf(422, "validation_failed", "Nama paket wajib (maks 80 karakter).")
	case len([]rune(p.Subtitle)) > 80:
		return errf(422, "validation_failed", "Subjudul maksimal 80 karakter.")
	case p.Price < 1000 || p.Price > 100_000_000:
		return errf(422, "validation_failed", "Harga Rp1.000 … Rp100.000.000.")
	case p.DurationHours < 1 || p.DurationHours > 24*366*2:
		return errf(422, "validation_failed", "Durasi 1 jam … 2 tahun.")
	}
	return nil
}

func (s *Service) createPlan(w http.ResponseWriter, r *http.Request, a *Admin) error {
	var p planReq
	if err := decode(r, &p); err != nil {
		return err
	}
	p.Code = strings.ToLower(strings.TrimSpace(p.Code))
	if !planCode.MatchString(p.Code) {
		return errf(422, "validation_failed", "Kode paket 2–30 huruf kecil/angka/-/_ (mis. quarterly).")
	}
	if err := p.validate(); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(r.Context(), `INSERT INTO plans(code, name, subtitle, price, duration_hours, popular, active, sort)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, p.Code, p.Name, p.Subtitle, p.Price, p.DurationHours, p.Popular, p.Active, p.Sort)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return errf(409, "conflict", "Kode paket sudah dipakai.")
	}
	if err != nil {
		return err
	}
	s.audit(r, a, "plan.created", "plan", p.Code, map[string]any{"plan": p})
	return s.listPlans(w, r, a)
}

func (s *Service) updatePlan(w http.ResponseWriter, r *http.Request, a *Admin) error {
	code := r.PathValue("code")
	var p planReq
	if err := decode(r, &p); err != nil {
		return err
	}
	if err := p.validate(); err != nil {
		return err
	}
	before, err := s.one(r.Context(), `SELECT name, subtitle, price, duration_hours, popular, active, sort FROM plans WHERE code=$1`, code)
	if err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(r.Context(), `UPDATE plans SET name=$2, subtitle=$3, price=$4, duration_hours=$5, popular=$6, active=$7, sort=$8
		WHERE code=$1`, code, p.Name, p.Subtitle, p.Price, p.DurationHours, p.Popular, p.Active, p.Sort); err != nil {
		return err
	}
	p.Code = code
	s.audit(r, a, "plan.updated", "plan", code, map[string]any{"before": before, "after": p})
	return s.listPlans(w, r, a)
}

// ---------------- pengaturan ----------------

func (s *Service) settingsPayload(r *http.Request) (map[string]any, error) {
	if err := s.Settings.Reload(r.Context()); err != nil {
		return nil, err
	}
	meta, err := s.rows(r.Context(), `SELECT st.key, st.updated_at, a.email AS updated_by FROM app_settings st LEFT JOIN admins a ON a.id=st.updated_by`)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"values": s.Settings.Get(), "defaults": s.Settings.DefaultValues(), "overridden": s.Settings.Overridden(),
		"meta": meta, "keys": settings.Keys,
		"system": map[string]any{
			"env": s.Cfg.Env, "public_url": s.Cfg.PublicURL, "doku_env": s.Cfg.DokuEnv,
			"doku_configured": s.Billing.Doku.Configured(), "doku_due_minutes": s.Cfg.DokuDueMinutes,
			"cookie_secure": s.Cfg.CookieSecure, "trust_proxy": s.Cfg.TrustProxy,
		},
	}, nil
}

func (s *Service) getSettings(w http.ResponseWriter, r *http.Request, a *Admin) error {
	out, err := s.settingsPayload(r)
	if err != nil {
		return err
	}
	writeJSON(w, 200, out)
	return nil
}

func (s *Service) putSettings(w http.ResponseWriter, r *http.Request, a *Admin) error {
	var req struct {
		Values map[string]json.RawMessage `json:"values"`
		Reset  []string                   `json:"reset"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	before := s.Settings.Get()
	after, err := s.Settings.Save(r.Context(), req.Values, req.Reset, a.ID)
	if err != nil {
		return errf(422, "validation_failed", err.Error())
	}
	s.audit(r, a, "settings.updated", "settings", "", map[string]any{"changed": diff(before, after), "reset": req.Reset})
	out, err := s.settingsPayload(r)
	if err != nil {
		return err
	}
	writeJSON(w, 200, out)
	return nil
}

func diff(a, b settings.Values) map[string]any {
	var ma, mb map[string]any
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	json.Unmarshal(ja, &ma)
	json.Unmarshal(jb, &mb)
	out := map[string]any{}
	for k, v := range mb {
		o, _ := json.Marshal(ma[k])
		n, _ := json.Marshal(v)
		if string(o) != string(n) {
			out[k] = map[string]any{"from": ma[k], "to": v}
		}
	}
	return out
}

// ---------------- akun admin ----------------

func (s *Service) listAdmins(w http.ResponseWriter, r *http.Request, a *Admin) error {
	data, err := s.rows(r.Context(), `SELECT id, email, name, role, disabled_at, last_login_at, created_at,
		(SELECT count(*) FROM admin_sessions WHERE admin_id=admins.id AND expires_at > now()) AS sessions
		FROM admins ORDER BY disabled_at NULLS FIRST, created_at`)
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"data": data, "roles": []string{"support", "finance", "superadmin"}})
	return nil
}

func (s *Service) createAdmin(w http.ResponseWriter, r *http.Request, a *Admin) error {
	var req struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Role     string `json:"role"`
		Password string `json:"password"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	var exists bool
	s.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM admins WHERE lower(email)=$1)`, email).Scan(&exists)
	if exists {
		return errf(409, "conflict", "Email admin sudah terdaftar.")
	}
	if _, err := CreateAdmin(r.Context(), s.DB, email, req.Password, req.Role); err != nil {
		return errf(422, "validation_failed", err.Error())
	}
	name := strings.TrimSpace(req.Name)
	if len([]rune(name)) > 80 {
		name = string([]rune(name)[:80])
	}
	s.DB.ExecContext(r.Context(), `UPDATE admins SET name=$2 WHERE lower(email)=$1`, email, name)
	s.audit(r, a, "admin.created", "admin", email, map[string]any{"role": req.Role})
	return s.listAdmins(w, r, a)
}

func (s *Service) patchAdmin(w http.ResponseWriter, r *http.Request, a *Admin) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var req struct {
		Name     *string `json:"name"`
		Role     *string `json:"role"`
		Disabled *bool   `json:"disabled"`
		Password *string `json:"password"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	target, err := s.one(r.Context(), `SELECT email, role, disabled_at IS NOT NULL AS disabled FROM admins WHERE id=$1`, id)
	if err != nil {
		return err
	}
	self := id == a.ID
	if self && ((req.Role != nil && *req.Role != a.Role) || (req.Disabled != nil && *req.Disabled)) {
		return errf(422, "validation_failed", "Tidak bisa menurunkan peran atau menonaktifkan akun sendiri.")
	}
	// Minimal harus tersisa satu superadmin aktif.
	if target["role"] == "superadmin" && ((req.Role != nil && *req.Role != "superadmin") || (req.Disabled != nil && *req.Disabled)) {
		var n int
		s.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM admins WHERE role='superadmin' AND disabled_at IS NULL AND id<>$1`, id).Scan(&n)
		if n == 0 {
			return errf(422, "validation_failed", "Harus tersisa minimal satu superadmin aktif.")
		}
	}
	detail := map[string]any{"email": target["email"]}
	ctx := r.Context()
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		if len([]rune(n)) > 80 {
			return errf(422, "validation_failed", "Nama maksimal 80 karakter.")
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE admins SET name=$2 WHERE id=$1`, id, n); err != nil {
			return err
		}
		detail["name"] = n
	}
	if req.Role != nil {
		if _, ok := Roles[*req.Role]; !ok {
			return errf(422, "validation_failed", "Peran tidak dikenal.")
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE admins SET role=$2 WHERE id=$1`, id, *req.Role); err != nil {
			return err
		}
		detail["role"] = map[string]any{"from": target["role"], "to": *req.Role}
	}
	if req.Password != nil {
		if err := setAdminPassword(ctx, s.DB, id, *req.Password); err != nil {
			return errf(422, "validation_failed", err.Error())
		}
		if !self {
			s.DB.ExecContext(ctx, `DELETE FROM admin_sessions WHERE admin_id=$1`, id)
		}
		detail["password_reset"] = true
	}
	if req.Disabled != nil {
		if _, err := s.DB.ExecContext(ctx, `UPDATE admins SET disabled_at = CASE WHEN $2 THEN COALESCE(disabled_at, now()) ELSE NULL END WHERE id=$1`,
			id, *req.Disabled); err != nil {
			return err
		}
		if *req.Disabled {
			s.DB.ExecContext(ctx, `DELETE FROM admin_sessions WHERE admin_id=$1`, id)
		}
		detail["disabled"] = *req.Disabled
	}
	s.audit(r, a, "admin.updated", "admin", id, detail)
	return s.listAdmins(w, r, a)
}

// ---------------- audit ----------------

func (s *Service) listAudit(w http.ResponseWriter, r *http.Request, a *Admin) error {
	q := r.URL.Query()
	var c cond
	if act := strings.TrimSpace(q.Get("action")); act != "" {
		c.add(`action LIKE ?`, esc(act)+"%")
	}
	if t := strings.TrimSpace(q.Get("q")); t != "" {
		c.add(`(admin_email ILIKE ? OR target_id = ? OR detail::text ILIKE ?)`, like(t), t, like(t))
	}
	if tt := q.Get("target_type"); tt != "" {
		c.add(`target_type = ?`, tt)
	}
	return s.paged(w, r, `id, admin_email, action, target_type, target_id, detail, ip, created_at`, `audit_events`,
		c.where(), `created_at DESC`, c.args, nil)
}
