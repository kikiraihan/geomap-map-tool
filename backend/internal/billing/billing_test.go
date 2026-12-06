package billing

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
	"sync"
	"testing"
	"time"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/api"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/config"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/db"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/payments/doku"
)

// Test integrasi: butuh PostgreSQL. Jalankan dengan
//
//	TOOLS_TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable go test ./...
//
// Setiap test membuat database sendiri lalu menghapusnya.
func testDB(t *testing.T) *sql.DB {
	t.Helper()
	base := os.Getenv("TOOLS_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TOOLS_TEST_DATABASE_URL kosong — test integrasi PostgreSQL dilewati")
	}
	ctx := context.Background()
	admin, err := db.Open(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("tools_test_%d", time.Now().UnixNano())
	if _, err := admin.ExecContext(ctx, `CREATE DATABASE `+name); err != nil {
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
		admin.ExecContext(ctx, `DROP DATABASE `+name+` WITH (FORCE)`)
		admin.Close()
	})
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	return conn
}

// poligon persegi kira-kira side×side meter di Jakarta.
func square(sideM float64, shift float64) string {
	d := sideM / 111320.0
	x, y := 106.827+shift, -6.175
	return fmt.Sprintf(`{"type":"Polygon","coordinates":[[[%f,%f],[%f,%f],[%f,%f],[%f,%f],[%f,%f]]]}`,
		x, y, x+d, y, x+d, y-d, x, y-d, x, y)
}

type env struct {
	t          *testing.T
	srv        *httptest.Server
	svc        *Service
	dokuStatus string
	dokuAmount int64
	mu         sync.Mutex
}

func setup(t *testing.T) *env {
	conn := testDB(t)
	e := &env{t: t, dokuStatus: "PENDING"}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		switch {
		case r.URL.Path == "/checkout/v1/payment":
			var body struct {
				Order struct {
					Amount int64 `json:"amount"`
				} `json:"order"`
			}
			raw, _ := io.ReadAll(r.Body)
			json.Unmarshal(raw, &body)
			e.dokuAmount = body.Order.Amount
			w.Write([]byte(`{"response":{"payment":{"url":"https://sandbox.doku.com/checkout-link-v2/x","token_id":"t"}}}`))
		case strings.HasPrefix(r.URL.Path, "/orders/v1/status/"):
			inv := strings.TrimPrefix(r.URL.Path, "/orders/v1/status/")
			fmt.Fprintf(w, `{"order":{"invoice_number":%q,"amount":"%d.00"},"transaction":{"status":%q},"channel":{"id":"QRIS"}}`, inv, e.dokuAmount, e.dokuStatus)
		}
	}))
	t.Cleanup(fake.Close)
	cfg := config.Config{FreeDailyDownloads: 1, FreeDailyDownloadsPerIP: 3, FreeMaxAreaM2: 100, PublicURL: "https://tools.test",
		DokuClientID: "MCH-1", DokuSecretKey: "secret"}
	e.svc = New(conn, cfg)
	e.svc.Doku = doku.New("MCH-1", "secret", fake.URL)
	s := &api.Server{Gate: e.svc, Middleware: e.svc.Middleware, Routes: e.svc.Routes}
	e.srv = httptest.NewServer(s.Handler())
	t.Cleanup(e.srv.Close)
	return e
}

func (e *env) client() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar}
}

func (e *env) post(c *http.Client, path, body string) (int, map[string]any) {
	e.t.Helper()
	resp, err := c.Post(e.srv.URL+path, "application/json", strings.NewReader(body))
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	json.Unmarshal(raw, &m)
	return resp.StatusCode, m
}

func TestFreeLimitsAndPremium(t *testing.T) {
	e := setup(t)
	small := square(8, 0)     // ± 64 m²
	small2 := square(8, 0.01) // poligon lain ± 64 m²
	big := square(12, 0)      // ± 144 m²

	anon := e.client()
	if code, m := e.post(anon, "/api/export?format=shp", small); code != 401 || m["code"] != "login_required" {
		t.Fatalf("tamu harus 401 login_required: %d %v", code, m)
	}

	c := e.client()
	if code, m := e.post(c, "/api/auth/register", `{"email":"Budi@Example.com","password":"rahasia123","name":"Budi"}`); code != 200 {
		t.Fatalf("register: %d %v", code, m)
	}
	if code, _ := e.post(e.client(), "/api/auth/register", `{"email":"budi@example.com","password":"rahasia123"}`); code != 409 {
		t.Fatalf("email ganda harus 409, dapat %d", code)
	}

	// Luas ≥ 100 m² ditolak untuk paket gratis.
	if code, m := e.post(c, "/api/export?format=shp", big); code != 402 || m["reason"] != "area_limit" {
		t.Fatalf("area_limit: %d %v", code, m)
	}
	// Unduhan pertama boleh; format lain dari poligon yang sama tidak memakai kuota.
	for _, f := range []string{"shp", "kml", "geojson", "csv"} {
		if code, m := e.post(c, "/api/export?format="+f, small); code != 200 {
			t.Fatalf("format %s: %d %v", f, code, m)
		}
	}
	// Poligon kedua di hari yang sama ditolak.
	if code, m := e.post(c, "/api/export/shp", small2); code != 402 || m["reason"] != "daily_quota" {
		t.Fatalf("daily_quota: %d %v", code, m)
	}
	// Poligon tidak valid tidak memakai kuota (422 lebih dulu).
	if code, _ := e.post(c, "/api/export/shp", `{"type":"Polygon","coordinates":[[[106.0,-6.0],[106.01,-6.01],[106.01,-6.0],[106.0,-6.01],[106.0,-6.0]]]}`); code != 422 {
		t.Fatalf("bowtie harus 422, dapat %d", code)
	}

	// Besok (WIB) kuota kembali.
	e.svc.Now = func() time.Time { return time.Now().Add(24 * time.Hour) }
	if code, m := e.post(c, "/api/export/shp", small2); code != 200 {
		t.Fatalf("hari berikutnya: %d %v", code, m)
	}
	e.svc.Now = time.Now

	// Beli Akses Harian.
	code, m := e.post(c, "/api/orders", `{"plan":"daily"}`)
	if code != 201 || m["payment_url"] == nil || m["amount"] != float64(29000) {
		t.Fatalf("order: %d %v", code, m)
	}
	id := int64(m["id"].(float64))
	// Masih pending → belum premium.
	if code, m := e.post(c, fmt.Sprintf("/api/orders/%d/refresh", id), ""); code != 200 || m["status"] != "pending" {
		t.Fatalf("refresh pending: %d %v", code, m)
	}
	if code, _ := e.post(c, "/api/export/shp", big); code != 402 {
		t.Fatalf("sebelum bayar harus 402, dapat %d", code)
	}

	// Notifikasi DOKU bertanda tangan → Check Status SUCCESS → akses aktif.
	e.mu.Lock()
	e.dokuStatus = "SUCCESS"
	e.mu.Unlock()
	var inv string
	e.svc.DB.QueryRow(`SELECT invoice_number FROM orders WHERE id=$1`, id).Scan(&inv)
	body := []byte(fmt.Sprintf(`{"order":{"invoice_number":%q,"amount":29000},"transaction":{"status":"SUCCESS"}}`, inv))
	notify := func(sig string) int {
		req, _ := http.NewRequest("POST", e.srv.URL+dokuNotifyPath, strings.NewReader(string(body)))
		ts := time.Now().UTC().Format("2006-01-02T15:04:05Z")
		req.Header.Set("Client-Id", "MCH-1")
		req.Header.Set("Request-Id", "n-1")
		req.Header.Set("Request-Timestamp", ts)
		if sig == "" {
			sig = doku.Sign("secret", "MCH-1", "n-1", ts, dokuNotifyPath, doku.Digest(body))
		}
		req.Header.Set("Signature", sig)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := notify("HMACSHA256=palsu"); code != 401 {
		t.Fatalf("signature palsu harus 401, dapat %d", code)
	}
	if code := notify(""); code != 200 {
		t.Fatalf("notifikasi: %d", code)
	}
	if code := notify(""); code != 200 { // notifikasi ganda tidak menambah dua kali
		t.Fatalf("notifikasi ulang: %d", code)
	}
	var grants int
	e.svc.DB.QueryRow(`SELECT count(*) FROM access_grants`).Scan(&grants)
	if grants != 1 {
		t.Fatalf("access_grants harus 1, dapat %d", grants)
	}
	for i := 0; i < 3; i++ {
		if code, m := e.post(c, "/api/export/shp", square(50+float64(i), 0.02*float64(i))); code != 200 {
			t.Fatalf("premium unduh #%d: %d %v", i, code, m)
		}
	}
	resp, _ := c.Get(e.srv.URL + "/api/me")
	var me map[string]any
	json.NewDecoder(resp.Body).Decode(&me)
	resp.Body.Close()
	if me["plan"].(map[string]any)["premium"] != true {
		t.Fatalf("me harus premium: %v", me)
	}

	// Beli lagi → diperpanjang dari akhir akses (≈ 48 jam dari sekarang).
	until1, _ := Grant(context.Background(), e.svc.DB, "budi@example.com", 24, "test")
	if d := time.Until(until1); d < 47*time.Hour || d > 49*time.Hour {
		t.Fatalf("perpanjangan salah: %v", d)
	}

	// Logout → kembali tamu.
	e.post(c, "/api/auth/logout", "")
	if code, _ := e.post(c, "/api/export/shp", small); code != 401 {
		t.Fatalf("setelah logout harus 401, dapat %d", code)
	}
	if code, _ := e.post(c, "/api/auth/login", `{"email":"budi@example.com","password":"salah-salah"}`); code != 401 {
		t.Fatalf("password salah harus 401")
	}
	if code, _ := e.post(c, "/api/auth/login", `{"email":"BUDI@example.com","password":"rahasia123"}`); code != 200 {
		t.Fatalf("login ulang gagal")
	}
}

func TestAmountMismatchNotGranted(t *testing.T) {
	e := setup(t)
	c := e.client()
	e.post(c, "/api/auth/register", `{"email":"a@b.id","password":"rahasia123"}`)
	_, m := e.post(c, "/api/orders", `{"plan":"weekly"}`)
	id := int64(m["id"].(float64))
	e.mu.Lock()
	e.dokuStatus, e.dokuAmount = "SUCCESS", 1000 // nominal dibayar tidak sama
	e.mu.Unlock()
	_, m = e.post(c, fmt.Sprintf("/api/orders/%d/refresh", id), "")
	if m["status"] != "pending" || m["gateway_status"] != "AMOUNT_MISMATCH" {
		t.Fatalf("nominal beda tidak boleh dibayar: %v", m)
	}
}

func TestConcurrentFreeDownloads(t *testing.T) {
	e := setup(t)
	c := e.client()
	e.post(c, "/api/auth/register", `{"email":"c@b.id","password":"rahasia123"}`)
	var wg sync.WaitGroup
	codes := make(chan int, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			resp, err := c.Post(e.srv.URL+"/api/export/shp", "application/json", strings.NewReader(square(5, 0.01*float64(i))))
			if err == nil {
				codes <- resp.StatusCode
				resp.Body.Close()
			}
		}(i)
	}
	wg.Wait()
	close(codes)
	ok := 0
	for c := range codes {
		if c == 200 {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("unduhan bersamaan: %d lolos, harus tepat 1", ok)
	}
}
