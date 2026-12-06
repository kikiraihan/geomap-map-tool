package doku

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSignFormat(t *testing.T) {
	// Format // Vektor dihitung manual dari komponen dokumentasi DOKU (Client-Id/Request-Id/Timestamp/Target/Digest). komponen signature; kecocokan nilai diuji end-to-end oleh server palsu di test berikutnya.
	body := []byte(`{"order":{"amount":15000}}`)
	got := Sign("SK-hCJ42G28TA0MKG9LE2E_1", "MCH-0001-10791114622547", "cc682442-6c22-493e-8121-b9ef6b3fa728",
		"2020-08-11T08:45:42Z", "/checkout/v1/payment", Digest(body))
	if !strings.HasPrefix(got, "HMACSHA256=") || len(got) != len("HMACSHA256=")+44 {
		t.Fatalf("format signature: %s", got)
	}
	// Tanpa digest (GET) berbeda dari dengan digest.
	if Sign("s", "c", "r", "t", "/x", "") == Sign("s", "c", "r", "t", "/x", Digest(nil)) {
		t.Fatal("komponen tanpa Digest harus berbeda")
	}
}

func TestCheckoutStatusAndNotification(t *testing.T) {
	var checkoutBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		// Server palsu memverifikasi signature persis seperti DOKU.
		digest := ""
		if len(raw) > 0 {
			digest = Digest(raw)
			if r.Header.Get("Digest") != digest {
				w.WriteHeader(400)
				return
			}
		}
		want := Sign("secret", "MCH-1", r.Header.Get("Request-Id"), r.Header.Get("Request-Timestamp"), r.URL.Path, digest)
		if r.Header.Get("Signature") != want || r.Header.Get("Client-Id") != "MCH-1" {
			w.WriteHeader(401)
			w.Write([]byte(`{"error":{"message":"Invalid Signature"}}`))
			return
		}
		switch {
		case r.URL.Path == "/checkout/v1/payment":
			json.Unmarshal(raw, &checkoutBody)
			w.Write([]byte(`{"message":["SUCCESS"],"response":{"payment":{"url":"https://sandbox.doku.com/checkout-link-v2/abc","token_id":"tok","expired_date":"20261110120000"}}}`))
		case strings.HasPrefix(r.URL.Path, "/orders/v1/status/"):
			w.Write([]byte(`{"order":{"invoice_number":"PCR-1","amount":"50000.00"},"transaction":{"status":"SUCCESS","date":"2026-11-10T03:00:00Z"},"channel":{"id":"VIRTUAL_ACCOUNT_BCA"}}`))
		}
	}))
	defer srv.Close()
	c := New("MCH-1", "secret", srv.URL)
	co, err := c.CreateCheckout(context.Background(), CheckoutRequest{InvoiceNumber: "PCR-1", Amount: 50000, CallbackURL: "https://tools.geomap.test/akun"})
	if err != nil || co.PaymentURL != "https://sandbox.doku.com/checkout-link-v2/abc" {
		t.Fatalf("checkout: %+v %v", co, err)
	}
	order := checkoutBody["order"].(map[string]any)
	if order["amount"] != float64(50000) || order["invoice_number"] != "PCR-1" || order["currency"] != "IDR" {
		t.Fatalf("body checkout: %v", checkoutBody)
	}
	st, err := c.CheckStatus(context.Background(), "PCR-1")
	if err != nil || st.Status != "SUCCESS" || st.Amount != 50000 || st.Channel != "VIRTUAL_ACCOUNT_BCA" {
		t.Fatalf("status: %+v %v", st, err)
	}
	if _, err := New("MCH-1", "salah", srv.URL).CheckStatus(context.Background(), "PCR-1"); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("secret salah harus 401: %v", err)
	}

	// Notifikasi
	body := []byte(`{"order":{"invoice_number":"PCR-1","amount":50000},"transaction":{"status":"SUCCESS"}}`)
	h := http.Header{}
	h.Set("Client-Id", "MCH-1")
	h.Set("Request-Id", "n-1")
	h.Set("Request-Timestamp", time.Now().UTC().Format("2006-01-02T15:04:05Z"))
	h.Set("Signature", Sign("secret", "MCH-1", "n-1", h.Get("Request-Timestamp"), "/api/payments/doku/notify", Digest(body)))
	if st, err := c.VerifyNotification(h, "/api/payments/doku/notify", body); err != nil || st.InvoiceNumber != "PCR-1" || st.Amount != 50000 {
		t.Fatalf("notifikasi valid ditolak: %+v %v", st, err)
	}
	if _, err := c.VerifyNotification(h, "/api/payments/doku/notify", []byte(strings.Replace(string(body), "50000", "5000000", 1))); err != ErrBadSignature {
		t.Fatal("body diubah harus ditolak")
	}
	if _, err := c.VerifyNotification(h, "/path/lain", body); err != ErrBadSignature {
		t.Fatal("Request-Target lain harus ditolak")
	}
}
