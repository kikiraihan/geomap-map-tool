// Disalin dari kikiraihan/pancar (internal/payments/doku) — pola DOKU Checkout yang sama.
// Package doku: klien DOKU Checkout (non-SNAP) untuk top up saldo.
//
//   - Buat pembayaran: POST /checkout/v1/payment → response.payment.url (halaman DOKU).
//   - Cek status:      GET  /orders/v1/status/{invoice_number} → transaction.status.
//   - Notifikasi:      DOKU POST ke notification URL kita, ditandatangani dengan pola yang sama.
//
// Signature (dokumen "Signature Component from Request Header"):
//
//	Client-Id:<id>\nRequest-Id:<id>\nRequest-Timestamp:<ISO8601 UTC>\nRequest-Target:<path>[\nDigest:<base64 sha256(body)>]
//	Signature: HMACSHA256=base64(HMAC-SHA256(secret key, komponen))
//
// Digest hanya untuk request ber-body (POST). Request-Target untuk notifikasi = path
// notification URL milik kita.
package doku

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	SandboxURL    = "https://api-sandbox.doku.com"
	ProductionURL = "https://api.doku.com"

	pathCheckout = "/checkout/v1/payment"
	pathStatus   = "/orders/v1/status/"
)

type Client struct {
	ClientID  string
	SecretKey string
	BaseURL   string
	HTTP      *http.Client
	Now       func() time.Time
}

func New(clientID, secretKey, baseURL string) *Client {
	return &Client{ClientID: clientID, SecretKey: secretKey, BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP: &http.Client{Timeout: 30 * time.Second}, Now: time.Now}
}

func (c *Client) Configured() bool { return c != nil && c.ClientID != "" && c.SecretKey != "" }

// Digest: base64(SHA-256(body)).
func Digest(body []byte) string {
	h := sha256.Sum256(body)
	return base64.StdEncoding.EncodeToString(h[:])
}

// Sign menghasilkan nilai header Signature. digest kosong = request tanpa body (GET).
func Sign(secret, clientID, requestID, timestamp, target, digest string) string {
	comp := "Client-Id:" + clientID + "\nRequest-Id:" + requestID + "\nRequest-Timestamp:" + timestamp + "\nRequest-Target:" + target
	if digest != "" {
		comp += "\nDigest:" + digest
	}
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(comp))
	return "HMACSHA256=" + base64.StdEncoding.EncodeToString(m.Sum(nil))
}

func newRequestID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// APIError: jawaban non-2xx dari DOKU.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("DOKU HTTP %d: %s", e.Status, e.Message) }

func (c *Client) do(ctx context.Context, method, target string, body []byte, out any) error {
	if !c.Configured() {
		return errors.New("DOKU belum dikonfigurasi (DOKU_CLIENT_ID / DOKU_SECRET_KEY)")
	}
	reqID := newRequestID()
	ts := c.Now().UTC().Format("2006-01-02T15:04:05Z")
	digest := ""
	var rd io.Reader
	if body != nil {
		digest = Digest(body)
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+target, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Client-Id", c.ClientID)
	req.Header.Set("Request-Id", reqID)
	req.Header.Set("Request-Timestamp", ts)
	req.Header.Set("Signature", Sign(c.SecretKey, c.ClientID, reqID, ts, target, digest))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Digest", digest)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("DOKU tidak bisa dijangkau: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		var e struct {
			Message any `json:"message"`
			Error   struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &e) == nil {
			if e.Error.Message != "" {
				msg = e.Error.Message
			} else if e.Message != nil {
				msg = fmt.Sprint(e.Message)
			}
		}
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return &APIError{Status: resp.StatusCode, Message: msg}
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("jawaban DOKU bukan JSON valid")
	}
	return nil
}

type Customer struct {
	ID    string `json:"id,omitempty"`
	Name  string `json:"name,omitempty"`
	Email string `json:"email,omitempty"`
}

type CheckoutRequest struct {
	InvoiceNumber string
	Amount        int64
	CallbackURL   string // halaman tujuan setelah bayar
	DueMinutes    int
	Customer      Customer
}

type Checkout struct {
	PaymentURL  string
	TokenID     string
	ExpiredDate string // yyyyMMddHHmmss (UTC+7)
}

// CreateCheckout membuat halaman pembayaran DOKU Checkout.
func (c *Client) CreateCheckout(ctx context.Context, r CheckoutRequest) (Checkout, error) {
	if r.DueMinutes <= 0 {
		r.DueMinutes = 60
	}
	body, _ := json.Marshal(map[string]any{
		"order": map[string]any{
			"amount": r.Amount, "invoice_number": r.InvoiceNumber, "currency": "IDR",
			"callback_url": r.CallbackURL, "auto_redirect": true, "language": "ID",
		},
		"payment":  map[string]any{"payment_due_date": r.DueMinutes},
		"customer": r.Customer,
	})
	var out struct {
		Response struct {
			Payment struct {
				URL         string `json:"url"`
				TokenID     string `json:"token_id"`
				ExpiredDate string `json:"expired_date"`
			} `json:"payment"`
		} `json:"response"`
	}
	if err := c.do(ctx, http.MethodPost, pathCheckout, body, &out); err != nil {
		return Checkout{}, err
	}
	u, err := url.Parse(out.Response.Payment.URL)
	if err != nil || u.Scheme != "https" {
		return Checkout{}, errors.New("DOKU tidak mengembalikan URL pembayaran yang valid")
	}
	return Checkout{PaymentURL: out.Response.Payment.URL, TokenID: out.Response.Payment.TokenID, ExpiredDate: out.Response.Payment.ExpiredDate}, nil
}

// Status transaksi (Check Status API / notifikasi). SUCCESS final berhasil; EXPIRED final
// gagal; FAILED → buat pembayaran baru; PENDING/TIMEOUT/REDIRECT belum final.
type Status struct {
	InvoiceNumber string
	Amount        int64
	Status        string
	Channel       string
	Date          string
}

type statusBody struct {
	Order struct {
		InvoiceNumber string          `json:"invoice_number"`
		Amount        json.RawMessage `json:"amount"` // DOKU kadang mengirim angka sebagai string
	} `json:"order"`
	Transaction struct {
		Status string `json:"status"`
		Date   string `json:"date"`
	} `json:"transaction"`
	Channel struct {
		ID string `json:"id"`
	} `json:"channel"`
}

func (b statusBody) toStatus() Status {
	amt := strings.Trim(string(b.Order.Amount), `"`)
	if i := strings.Index(amt, "."); i >= 0 { // "20000.00"
		amt = amt[:i]
	}
	n, _ := strconv.ParseInt(amt, 10, 64)
	return Status{InvoiceNumber: b.Order.InvoiceNumber, Amount: n, Status: strings.ToUpper(b.Transaction.Status),
		Channel: b.Channel.ID, Date: b.Transaction.Date}
}

func (c *Client) CheckStatus(ctx context.Context, invoice string) (Status, error) {
	var b statusBody
	if err := c.do(ctx, http.MethodGet, pathStatus+url.PathEscape(invoice), nil, &b); err != nil {
		return Status{}, err
	}
	return b.toStatus(), nil
}

var ErrBadSignature = errors.New("signature notifikasi DOKU tidak valid")

// VerifyNotification memeriksa header notifikasi DOKU (Client-Id cocok, Signature dihitung
// ulang dengan Request-Target = path notification URL kita) lalu mengurai body-nya.
func (c *Client) VerifyNotification(h http.Header, target string, body []byte) (Status, error) {
	if !c.Configured() || h.Get("Client-Id") != c.ClientID {
		return Status{}, ErrBadSignature
	}
	want := Sign(c.SecretKey, c.ClientID, h.Get("Request-Id"), h.Get("Request-Timestamp"), target, Digest(body))
	if !hmac.Equal([]byte(want), []byte(h.Get("Signature"))) {
		return Status{}, ErrBadSignature
	}
	var b statusBody
	if err := json.Unmarshal(body, &b); err != nil || b.Order.InvoiceNumber == "" {
		return Status{}, errors.New("body notifikasi DOKU tidak valid")
	}
	return b.toStatus(), nil
}
