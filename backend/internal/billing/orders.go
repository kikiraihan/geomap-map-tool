package billing

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/payments/doku"
)

// Pembelian Akses Penuh lewat DOKU Checkout (pola top up kikiraihan/pancar).
//
// Aturan keamanan:
//   - Akses TIDAK PERNAH ditambah dari redirect browser.
//   - Notifikasi DOKU diverifikasi signature-nya, lalu status dicek ulang lewat Check Status
//     API (sumber kebenaran); invoice & nominal harus sama persis.
//   - Status paid + perpanjangan akses terjadi dalam satu transaksi dengan baris order dikunci,
//     dan access_grants.order_id UNIQUE — notifikasi ganda tidak pernah menambah dua kali.

const dokuNotifyPath = "/api/payments/doku/notify"

const invoiceAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// newInvoiceNumber: GMT + yymmdd + 10 karakter acak (tanpa simbol, ≤ 30 karakter).
func newInvoiceNumber(now time.Time) string {
	b := make([]byte, 10)
	rand.Read(b)
	for i := range b {
		b[i] = invoiceAlphabet[int(b[i])%len(invoiceAlphabet)]
	}
	return "GMT" + now.UTC().Format("060102") + string(b)
}

func needUser(r *http.Request) (*User, error) {
	u := UserFrom(r.Context())
	if u == nil {
		return nil, errf(401, "login_required", "Silakan masuk dulu.")
	}
	return u, nil
}

func (s *Service) createOrder(w http.ResponseWriter, r *http.Request) error {
	u, err := needUser(r)
	if err != nil {
		return err
	}
	var req struct {
		Plan string `json:"plan"`
	}
	if err := decode(r, &req); err != nil {
		return err
	}
	if !s.PaymentsEnabled() {
		return errf(503, "payment_unavailable", "Pembayaran online belum aktif. Hubungi admin GeoMap.")
	}
	var p Plan
	err = s.DB.QueryRowContext(r.Context(), `SELECT code, name, price, duration_hours FROM plans WHERE code=$1 AND active`, req.Plan).
		Scan(&p.Code, &p.Name, &p.Price, &p.DurationHours)
	if errors.Is(err, sql.ErrNoRows) {
		return errf(422, "validation_failed", "Paket tidak ditemukan.")
	}
	if err != nil {
		return err
	}
	var pending int
	s.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM orders WHERE user_id=$1 AND status='pending' AND created_at > now() - interval '1 hour'`,
		u.ID).Scan(&pending)
	if pending >= 5 {
		return errf(429, "too_many_pending", "Masih ada 5 pembayaran menunggu. Selesaikan atau tunggu kedaluwarsa.")
	}
	inv := newInvoiceNumber(s.now())
	due := max(s.Cfg.DokuDueMinutes, 5)
	expires := s.now().Add(time.Duration(due) * time.Minute)
	var id int64
	if err := s.DB.QueryRowContext(r.Context(), `INSERT INTO orders(user_id, plan_code, plan_name, amount, duration_hours, invoice_number, expires_at)
		VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`, u.ID, p.Code, p.Name, p.Price, p.DurationHours, inv, expires).Scan(&id); err != nil {
		return err
	}
	name := u.Name
	if name == "" {
		name = u.Email
	}
	if r := []rune(name); len(r) > 50 {
		name = string(r[:50])
	}
	co, err := s.Doku.CreateCheckout(r.Context(), doku.CheckoutRequest{InvoiceNumber: inv, Amount: p.Price, DueMinutes: due,
		CallbackURL: s.Cfg.PublicURL + "/akun?order=" + strconv.FormatInt(id, 10),
		Customer:    doku.Customer{ID: "user-" + strconv.FormatInt(u.ID, 10), Name: name, Email: u.Email}})
	if err != nil {
		slog.Error("DOKU checkout gagal", "invoice", inv, "err", err)
		s.DB.ExecContext(r.Context(), `UPDATE orders SET status='failed', gateway_status='CHECKOUT_ERROR' WHERE id=$1`, id)
		return errf(502, "payment_error", "Gagal membuat halaman pembayaran DOKU. Coba lagi beberapa saat.")
	}
	s.DB.ExecContext(r.Context(), `UPDATE orders SET payment_url=$2, gateway_status='PENDING' WHERE id=$1`, id, co.PaymentURL)
	slog.Info("order dibuat", "id", id, "user", u.ID, "plan", p.Code, "invoice", inv)
	writeJSON(w, 201, map[string]any{"id": id, "invoice_number": inv, "amount": p.Price, "payment_url": co.PaymentURL, "expires_at": expires})
	return nil
}

const orderCols = `id, plan_code, plan_name, amount, duration_hours, invoice_number, status, gateway_status, payment_channel, payment_url, expires_at, paid_at, created_at`

func scanOrder(sc interface{ Scan(...any) error }) (map[string]any, error) {
	var id int64
	var amount int64
	var hours int
	var code, name, inv, status, gw, ch, url string
	var exp, created time.Time
	var paid sql.NullTime
	if err := sc.Scan(&id, &code, &name, &amount, &hours, &inv, &status, &gw, &ch, &url, &exp, &paid, &created); err != nil {
		return nil, err
	}
	m := map[string]any{"id": id, "plan_code": code, "plan_name": name, "amount": amount, "duration_hours": hours,
		"invoice_number": inv, "status": status, "gateway_status": gw, "payment_channel": ch, "expires_at": exp,
		"paid_at": nil, "created_at": created}
	if paid.Valid {
		m["paid_at"] = paid.Time
	}
	if status == "pending" {
		m["payment_url"] = url // link hanya relevan selama belum dibayar
	}
	return m, nil
}

func (s *Service) listOrders(w http.ResponseWriter, r *http.Request) error {
	u, err := needUser(r)
	if err != nil {
		return err
	}
	rows, err := s.DB.QueryContext(r.Context(), `SELECT `+orderCols+` FROM orders WHERE user_id=$1 ORDER BY created_at DESC LIMIT 50`, u.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		m, err := scanOrder(rows)
		if err != nil {
			return err
		}
		out = append(out, m)
	}
	writeJSON(w, 200, map[string]any{"data": out})
	return nil
}

// refreshOrder: user kembali dari halaman DOKU → cek status ke DOKU (bukan percaya redirect).
func (s *Service) refreshOrder(w http.ResponseWriter, r *http.Request) error {
	u, err := needUser(r)
	if err != nil {
		return err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return errf(404, "not_found", "Order tidak ditemukan.")
	}
	var ok bool
	s.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM orders WHERE id=$1 AND user_id=$2)`, id, u.ID).Scan(&ok)
	if !ok {
		return errf(404, "not_found", "Order tidak ditemukan.")
	}
	if err := s.reconcileOrder(r.Context(), id); err != nil {
		slog.Warn("cek status order", "id", id, "err", err)
	}
	m, err := scanOrder(s.DB.QueryRowContext(r.Context(), `SELECT `+orderCols+` FROM orders WHERE id=$1`, id))
	if err != nil {
		return err
	}
	writeJSON(w, 200, m)
	return nil
}

// dokuNotify: HTTP Notification DOKU. Signature diverifikasi dengan Request-Target = path
// endpoint ini; isi notifikasi hanya pemicu — status final diambil dari Check Status API.
func (s *Service) dokuNotify(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		http.Error(w, "bad request", 400)
		return
	}
	st, err := s.Doku.VerifyNotification(r.Header, dokuNotifyPath, body)
	if err != nil {
		slog.Warn("notifikasi DOKU ditolak", "err", err, "ip", s.ip(r))
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}
	var id int64
	err = s.DB.QueryRowContext(r.Context(), `UPDATE orders SET last_notification=$2 WHERE invoice_number=$1 RETURNING id`,
		st.InvoiceNumber, string(body)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		slog.Warn("notifikasi DOKU untuk invoice tidak dikenal", "invoice", st.InvoiceNumber)
		w.WriteHeader(200) // jangan buat DOKU mengulang terus untuk invoice yang bukan milik kita
		return
	}
	if err != nil {
		http.Error(w, "error", 500)
		return
	}
	if err := s.reconcileOrder(r.Context(), id); err != nil {
		slog.Warn("rekonsiliasi order dari notifikasi gagal", "invoice", st.InvoiceNumber, "err", err)
		http.Error(w, "retry", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(200)
}

// reconcileOrder mengambil status dari Check Status API DOKU lalu menyelesaikan order.
func (s *Service) reconcileOrder(ctx context.Context, id int64) error {
	var inv, status string
	var expires time.Time
	if err := s.DB.QueryRowContext(ctx, `SELECT invoice_number, status, expires_at FROM orders WHERE id=$1`, id).
		Scan(&inv, &status, &expires); err != nil {
		return err
	}
	if status == "paid" {
		return nil
	}
	st, err := s.Doku.CheckStatus(ctx, inv)
	s.DB.ExecContext(ctx, `UPDATE orders SET last_checked_at=now() WHERE id=$1`, id)
	if err != nil {
		var ae *doku.APIError
		if errors.As(err, &ae) && ae.Status == 404 && s.now().After(expires.Add(time.Hour)) {
			s.DB.ExecContext(ctx, `UPDATE orders SET status='expired', gateway_status='NOT_FOUND' WHERE id=$1 AND status='pending'`, id)
			return nil
		}
		return err
	}
	return s.settleOrder(ctx, id, st)
}

func (s *Service) settleOrder(ctx context.Context, id int64, st doku.Status) error {
	switch st.Status {
	case "SUCCESS":
		var userID int64
		var inv string
		var amount int64
		var hours int
		var until time.Time
		granted := false
		err := inTx(ctx, s.DB, func(tx *sql.Tx) error {
			err := tx.QueryRowContext(ctx, `SELECT user_id, invoice_number, amount, duration_hours FROM orders WHERE id=$1 AND status <> 'paid' FOR UPDATE`, id).
				Scan(&userID, &inv, &amount, &hours)
			if errors.Is(err, sql.ErrNoRows) {
				return nil // sudah dibayar sebelumnya
			}
			if err != nil {
				return err
			}
			if st.InvoiceNumber != inv || st.Amount != amount {
				_, err := tx.ExecContext(ctx, `UPDATE orders SET gateway_status='AMOUNT_MISMATCH' WHERE id=$1`, id)
				slog.Error("order DOKU: nominal/invoice tidak cocok — akses TIDAK ditambah", "id", id, "want", amount, "got", st.Amount, "invoice", st.InvoiceNumber)
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE orders SET status='paid', paid_at=now(), gateway_status='SUCCESS', payment_channel=$2 WHERE id=$1`,
				id, st.Channel); err != nil {
				return err
			}
			until, err = extendAccess(ctx, tx, userID, hours, "order", sql.NullInt64{Int64: id, Valid: true}, "Pembayaran DOKU "+inv)
			granted = err == nil
			return err
		})
		if err != nil {
			return err
		}
		if granted {
			slog.Info("order dibayar", "id", id, "user", userID, "invoice", inv, "channel", st.Channel, "until", until)
		}
		return nil
	case "EXPIRED":
		_, err := s.DB.ExecContext(ctx, `UPDATE orders SET status='expired', gateway_status=$2 WHERE id=$1 AND status='pending'`, id, st.Status)
		return err
	case "FAILED":
		_, err := s.DB.ExecContext(ctx, `UPDATE orders SET status='failed', gateway_status=$2 WHERE id=$1 AND status='pending'`, id, st.Status)
		return err
	default: // PENDING, TIMEOUT, REDIRECT, … belum final
		_, err := s.DB.ExecContext(ctx, `UPDATE orders SET gateway_status=$2 WHERE id=$1 AND status='pending'`, id, st.Status)
		return err
	}
}

// extendAccess memperpanjang premium_until: dihitung dari akhir akses yang masih aktif, atau
// dari sekarang bila sudah habis. Dipakai pembayaran DOKU dan CLI `user:grant`.
func extendAccess(ctx context.Context, tx *sql.Tx, userID int64, hours int, source string, orderID sql.NullInt64, note string) (time.Time, error) {
	var from, until time.Time
	err := tx.QueryRowContext(ctx, `UPDATE users SET premium_until = GREATEST(COALESCE(premium_until, now()), now()) + make_interval(hours => $2)
		WHERE id=$1 RETURNING premium_until - make_interval(hours => $2), premium_until`, userID, hours).Scan(&from, &until)
	if err != nil {
		return time.Time{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO access_grants(user_id, order_id, source, hours, valid_from, valid_until, note) VALUES($1,$2,$3,$4,$5,$6,$7)`,
		userID, orderID, source, hours, from, until, note)
	return until, err
}

// ReconcileOrder: cek status order ke DOKU (dipakai dashboard admin).
func (s *Service) ReconcileOrder(ctx context.Context, id int64) error {
	return s.reconcileOrder(ctx, id)
}

// GrantUser memberi akses penuh manual dari dashboard admin (adminID dicatat di riwayat).
func GrantUser(ctx context.Context, db *sql.DB, userID int64, hours int, note string, adminID int64) (time.Time, error) {
	if hours <= 0 || hours > 24*366*5 {
		return time.Time{}, errors.New("jumlah jam harus 1 … 43920")
	}
	var until time.Time
	err := inTx(ctx, db, func(tx *sql.Tx) error {
		var id int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 FOR UPDATE`, userID).Scan(&id); err != nil {
			return err
		}
		var err error
		if until, err = extendAccess(ctx, tx, id, hours, "manual", sql.NullInt64{}, note); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE access_grants SET admin_id=$2 WHERE id=(SELECT max(id) FROM access_grants WHERE user_id=$1)`, id, adminID)
		return err
	})
	return until, err
}

// SetAccessUntil mengatur akhir akses penuh secara langsung (nil/masa lalu = cabut akses).
func SetAccessUntil(ctx context.Context, db *sql.DB, userID int64, until *time.Time, note string, adminID int64) error {
	return inTx(ctx, db, func(tx *sql.Tx) error {
		var old sql.NullTime
		if err := tx.QueryRowContext(ctx, `SELECT premium_until FROM users WHERE id=$1 FOR UPDATE`, userID).Scan(&old); err != nil {
			return err
		}
		now := time.Now()
		oldEnd := now
		if old.Valid && old.Time.After(now) {
			oldEnd = old.Time
		}
		newEnd := now
		var val any
		if until != nil {
			val = *until
			if until.After(now) {
				newEnd = *until
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET premium_until=$2 WHERE id=$1`, userID, val); err != nil {
			return err
		}
		hours := int(newEnd.Sub(oldEnd).Round(time.Hour) / time.Hour)
		_, err := tx.ExecContext(ctx, `INSERT INTO access_grants(user_id, source, hours, valid_from, valid_until, note, admin_id)
			VALUES($1,'adjust',$2,$3,$4,$5,$6)`, userID, hours, now, newEnd, note, adminID)
		return err
	})
}

// Grant memberi akses penuh manual (mis. transfer bank langsung, kompensasi). CLI admin.
func Grant(ctx context.Context, db *sql.DB, email string, hours int, note string) (time.Time, error) {
	if hours <= 0 {
		return time.Time{}, errors.New("jumlah jam harus > 0")
	}
	var until time.Time
	err := inTx(ctx, db, func(tx *sql.Tx) error {
		var id int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE lower(email)=lower($1) FOR UPDATE`, email).Scan(&id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("user %s tidak ditemukan (minta pengguna mendaftar dulu)", email)
			}
			return err
		}
		var err error
		until, err = extendAccess(ctx, tx, id, hours, "manual", sql.NullInt64{}, note)
		return err
	})
	return until, err
}

// RunReconciler: jaring pengaman bila notifikasi DOKU tidak sampai. Order pending ≥ 1 menit
// dicek paling sering tiap 2 menit, sampai 24 jam setelah batas bayar.
func (s *Service) RunReconciler(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.reconcilePending(ctx)
		}
	}
}

func (s *Service) reconcilePending(ctx context.Context) {
	if !s.Doku.Configured() {
		return
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM orders WHERE status='pending' AND created_at < now() - interval '1 minute'
		AND (last_checked_at IS NULL OR last_checked_at < now() - interval '2 minutes') ORDER BY created_at LIMIT 50`)
	if err != nil {
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if err := s.reconcileOrder(ctx, id); err != nil {
			slog.Warn("rekonsiliasi order", "id", id, "err", err)
		}
	}
	s.DB.ExecContext(ctx, `UPDATE orders SET status='expired' WHERE status='pending' AND expires_at < now() - interval '24 hours'`)
}
