package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/api"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/billing"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/config"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/db"
)

// Test integrasi (PostgreSQL): TOOLS_TEST_DATABASE_URL=postgres://... go test ./internal/admin/
func testDB(t *testing.T) *sql.DB {
	t.Helper()
	base := os.Getenv("TOOLS_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TOOLS_TEST_DATABASE_URL kosong — test integrasi PostgreSQL dilewati")
	}
	ctx := context.Background()
	root, err := db.Open(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("tools_admin_test_%d", time.Now().UnixNano())
	if _, err := root.ExecContext(ctx, `CREATE DATABASE `+name); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(base)
	u.Path = "/" + name
	conn, err := db.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn.Close()
		root.ExecContext(ctx, `DROP DATABASE `+name+` WITH (FORCE)`)
		root.Close()
	})
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	return conn
}

type env struct {
	t   *testing.T
	srv *httptest.Server
	db  *sql.DB
}

func setup(t *testing.T) *env {
	conn := testDB(t)
	cfg := config.Config{FreeDailyDownloads: 1, FreeDailyDownloadsPerIP: 3, FreeMaxAreaM2: 100, PublicURL: "https://tools.test", ParcelMinZoom: 17}
	bill := billing.New(conn, cfg)
	adm := New(conn, cfg, bill)
	s := &api.Server{Gate: bill, Middleware: bill.Middleware, Routes: func(mux *http.ServeMux) {
		bill.Routes(mux)
		adm.Routes(mux)
	}}
	e := &env{t: t, srv: httptest.NewServer(s.Handler()), db: conn}
	t.Cleanup(e.srv.Close)
	return e
}

func client() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar}
}

func (e *env) do(c *http.Client, method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	json.Unmarshal(raw, &m)
	return resp.StatusCode, m
}

func (e *env) login(email, pass string) *http.Client {
	e.t.Helper()
	c := client()
	if code, m := e.do(c, "POST", "/api/admin/auth/login", map[string]any{"email": email, "password": pass}); code != 200 {
		e.t.Fatalf("login admin %s: %d %v", email, code, m)
	}
	return c
}

func square(sideM float64) string {
	d := sideM / 111320.0
	x, y := 106.827, -6.175
	return fmt.Sprintf(`{"type":"Polygon","coordinates":[[[%f,%f],[%f,%f],[%f,%f],[%f,%f],[%f,%f]]]}`,
		x, y, x+d, y, x+d, y-d, x, y-d, x, y)
}

func TestAdminFlow(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := CreateAdmin(ctx, e.db, "root@geomap.test", "rahasia-panjang-1", "superadmin"); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateAdmin(ctx, e.db, "cs@geomap.test", "pendek", "support"); err == nil {
		t.Fatal("password admin < 10 karakter harus ditolak")
	}

	// Tanpa sesi → 401; password salah → 401.
	if code, _ := e.do(client(), "GET", "/api/admin/overview", nil); code != 401 {
		t.Fatalf("tanpa sesi harus 401, dapat %d", code)
	}
	if code, _ := e.do(client(), "POST", "/api/admin/auth/login", map[string]any{"email": "root@geomap.test", "password": "salah-salah-salah"}); code != 401 {
		t.Fatalf("password salah harus 401, dapat %d", code)
	}
	root := e.login("ROOT@geomap.test", "rahasia-panjang-1")

	// Cookie sesi pengguna biasa tidak berlaku untuk admin.
	user := client()
	if code, m := e.do(user, "POST", "/api/auth/register", map[string]any{"email": "budi@contoh.id", "password": "password123"}); code != 200 {
		t.Fatalf("daftar: %d %v", code, m)
	}
	if code, _ := e.do(user, "GET", "/api/admin/overview", nil); code != 401 {
		t.Fatalf("sesi pengguna tidak boleh masuk admin, dapat %d", code)
	}

	code, ov := e.do(root, "GET", "/api/admin/overview", nil)
	if code != 200 || ov["stats"].(map[string]any)["users_total"].(float64) != 1 || len(ov["series"].([]any)) != 14 {
		t.Fatalf("overview: %d %v", code, ov)
	}
	_, list := e.do(root, "GET", "/api/admin/users?q=budi", nil)
	if list["total"].(float64) != 1 {
		t.Fatalf("cari pengguna: %v", list)
	}
	uid := int64(list["data"].([]any)[0].(map[string]any)["id"].(float64))
	up := fmt.Sprintf("/api/admin/users/%d", uid)

	// Area 144 m² ditolak paket gratis → ubah batas lewat Pengaturan → lolos.
	big := square(12)
	if code, m := e.do(user, "POST", "/api/export?format=geojson", json.RawMessage(big)); code != 402 || m["reason"] != "area_limit" {
		t.Fatalf("harus area_limit: %d %v", code, m)
	}
	if code, m := e.do(root, "PUT", "/api/admin/settings", map[string]any{"values": map[string]any{"free_max_area_m2": 500, "announcement": "Promo!"}}); code != 200 {
		t.Fatalf("simpan pengaturan: %d %v", code, m)
	}
	if code, m := e.do(user, "POST", "/api/export?format=geojson", json.RawMessage(big)); code != 200 {
		t.Fatalf("setelah batas dinaikkan harus 200: %d %v", code, m)
	}
	if code, m := e.do(root, "PUT", "/api/admin/settings", map[string]any{"values": map[string]any{"parcel_min_zoom": 3}}); code != 422 {
		t.Fatalf("zoom 3 harus ditolak: %d %v", code, m)
	}
	if code, m := e.do(root, "PUT", "/api/admin/settings", map[string]any{"values": map[string]any{"free_daily_downloads": "banyak"}}); code != 422 {
		t.Fatalf("tipe salah harus ditolak: %d %v", code, m)
	}
	_, st := e.do(root, "GET", "/api/admin/settings", nil)
	if st["values"].(map[string]any)["announcement"] != "Promo!" || st["overridden"].(map[string]any)["free_max_area_m2"] != true {
		t.Fatalf("pengaturan: %v", st)
	}
	if code, m := e.do(root, "PUT", "/api/admin/settings", map[string]any{"reset": []string{"free_max_area_m2"}}); code != 200 ||
		m["values"].(map[string]any)["free_max_area_m2"].(float64) != 100 {
		t.Fatalf("reset ke .env: %d %v", code, m)
	}

	// Beri akses penuh 24 jam (catatan wajib) → premium; cabut → tidak.
	if code, _ := e.do(root, "POST", up+"/grant", map[string]any{"hours": 24, "note": ""}); code != 422 {
		t.Fatal("grant tanpa catatan harus 422")
	}
	code, d := e.do(root, "POST", up+"/grant", map[string]any{"hours": 24, "note": "transfer BCA"})
	if code != 200 || d["user"].(map[string]any)["premium"] != true || len(d["grants"].([]any)) != 1 {
		t.Fatalf("grant: %d %v", code, d)
	}
	_, me := e.do(user, "GET", "/api/me", nil)
	if me["plan"].(map[string]any)["premium"] != true {
		t.Fatalf("pengguna harus premium: %v", me)
	}
	code, d = e.do(root, "POST", up+"/access", map[string]any{"until": nil, "note": "refund"})
	if code != 200 || d["user"].(map[string]any)["premium"] != false {
		t.Fatalf("cabut akses: %d %v", code, d)
	}
	g := d["grants"].([]any)[0].(map[string]any)
	if g["source"] != "adjust" || g["admin_email"] != "root@geomap.test" {
		t.Fatalf("riwayat cabut: %v", g)
	}

	// Paket: ubah harga + buat paket baru; validasi harga.
	if code, m := e.do(root, "PUT", "/api/admin/plans/daily", map[string]any{"name": "Harian", "subtitle": "24 jam", "price": 35000,
		"duration_hours": 24, "popular": false, "active": true, "sort": 1}); code != 200 {
		t.Fatalf("ubah paket: %d %v", code, m)
	}
	var price int64
	e.db.QueryRow(`SELECT price FROM plans WHERE code='daily'`).Scan(&price)
	if price != 35000 {
		t.Fatalf("harga harus 35000, dapat %d", price)
	}
	if code, _ := e.do(root, "POST", "/api/admin/plans", map[string]any{"code": "Q 1", "name": "x", "price": 10, "duration_hours": 1}); code != 422 {
		t.Fatal("paket tidak valid harus 422")
	}

	// Admin support: boleh lihat & blokir pengguna, tidak boleh grant / pengaturan / kelola admin.
	if code, m := e.do(root, "POST", "/api/admin/admins", map[string]any{"email": "cs@geomap.test", "name": "CS", "role": "support",
		"password": "rahasia-cs-123"}); code != 200 {
		t.Fatalf("buat admin: %d %v", code, m)
	}
	cs := e.login("cs@geomap.test", "rahasia-cs-123")
	for _, c := range []struct{ method, path string }{
		{"POST", up + "/grant"}, {"PUT", "/api/admin/settings"}, {"GET", "/api/admin/admins"}, {"PUT", "/api/admin/plans/daily"},
	} {
		if code, _ := e.do(cs, c.method, c.path, map[string]any{}); code != 403 {
			t.Fatalf("support %s %s harus 403, dapat %d", c.method, c.path, code)
		}
	}
	if code, m := e.do(cs, "POST", up+"/disable", map[string]any{"disabled": true, "reason": "spam"}); code != 200 {
		t.Fatalf("blokir: %d %v", code, m)
	}
	// Pengguna diblokir: sesi lama hangus & tidak bisa masuk.
	if _, me := e.do(user, "GET", "/api/me", nil); me["user"] != nil {
		t.Fatalf("sesi pengguna diblokir harus hangus: %v", me)
	}
	if code, m := e.do(client(), "POST", "/api/auth/login", map[string]any{"email": "budi@contoh.id", "password": "password123"}); code != 403 ||
		m["code"] != "account_disabled" {
		t.Fatalf("login diblokir: %d %v", code, m)
	}

	// Superadmin tidak bisa menonaktifkan diri / menurunkan superadmin terakhir.
	var rootID int64
	e.db.QueryRow(`SELECT id FROM admins WHERE email='root@geomap.test'`).Scan(&rootID)
	if code, _ := e.do(root, "PATCH", fmt.Sprintf("/api/admin/admins/%d", rootID), map[string]any{"disabled": true}); code != 422 {
		t.Fatal("nonaktifkan diri sendiri harus 422")
	}
	var csID int64
	e.db.QueryRow(`SELECT id FROM admins WHERE email='cs@geomap.test'`).Scan(&csID)
	if code, _ := e.do(root, "PATCH", fmt.Sprintf("/api/admin/admins/%d", csID), map[string]any{"disabled": true}); code != 200 {
		t.Fatal("nonaktifkan admin lain harus 200")
	}
	if code, _ := e.do(cs, "GET", "/api/admin/overview", nil); code != 401 {
		t.Fatal("sesi admin nonaktif harus hangus")
	}

	// Audit mencatat semua aksi.
	_, au := e.do(root, "GET", "/api/admin/audit?action=user.", nil)
	if au["total"].(float64) != 3 { // grant, cabut, blokir
		t.Fatalf("audit user.*: %v", au)
	}
	_, au = e.do(root, "GET", "/api/admin/audit?action=settings", nil)
	if au["total"].(float64) != 2 {
		t.Fatalf("audit settings harus 2 (simpan + reset; yang ditolak tidak dicatat): %v", au)
	}
	// Daftar lain bisa dibuka.
	for _, p := range []string{"/api/admin/orders", "/api/admin/grants", "/api/admin/downloads", "/api/admin/plans", "/api/admin/admins", up} {
		if code, m := e.do(root, "GET", p, nil); code != 200 {
			t.Fatalf("GET %s: %d %v", p, code, m)
		}
	}
	// Logout admin.
	e.do(root, "POST", "/api/admin/auth/logout", nil)
	if code, _ := e.do(root, "GET", "/api/admin/auth/me", nil); code != 401 {
		t.Fatal("setelah logout harus 401")
	}
}
