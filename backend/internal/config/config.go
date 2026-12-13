// Package config membaca konfigurasi dari environment (.env di Docker Compose).
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Env          string // production | development
	PublicURL    string // https://tools.geomap.id (tanpa garis miring akhir)
	Addr         string
	StaticDir    string
	DatabaseURL  string
	TrustProxy   bool
	CookieSecure bool

	// Paket gratis
	FreeDailyDownloads      int     // jumlah unduhan (poligon berbeda) per akun per hari (WIB)
	FreeDailyDownloadsPerIP int     // batas per IP per hari, mencegah banyak akun dari satu perangkat
	FreeMaxAreaM2           float64 // luas total maksimal (m²), harus LEBIH KECIL dari nilai ini

	// DOKU Checkout
	DokuClientID        string
	DokuSecretKey       string
	DokuEnv             string
	DokuDueMinutes      int
	DokuBaseURLOverride string // DOKU_BASE_URL: hanya untuk uji (server DOKU palsu)

	// Lapisan persil (magnet). URL template berisi {minx},{miny},{maxx},{maxy} (WGS 84),
	// harus mengembalikan GeoJSON FeatureCollection. Kosong = lapisan persil server mati.
	ParcelSourceURL  string
	ParcelSourceName string
	ParcelSourceLink string
	ParcelMinZoom    int

	// Lapisan tematik di peta (URL tile XYZ berisi {z}{x}{y}, atau URL WMS berisi layers=…).
	// Kosong = lapisan tidak ditampilkan. Bisa ditimpa dari dashboard admin.
	PolaRuangURL      string
	PetaPertanahanURL string

	ContactEmail string
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func envInt(key string, def int) int {
	n, err := strconv.Atoi(env(key, ""))
	if err != nil {
		return def
	}
	return n
}

func envFloat(key string, def float64) float64 {
	n, err := strconv.ParseFloat(env(key, ""), 64)
	if err != nil {
		return def
	}
	return n
}

func envBool(key string, def bool) bool {
	switch strings.ToLower(env(key, "")) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}

// Load membaca seluruh konfigurasi. PORT/STATIC_DIR dipertahankan dari versi awal.
func Load() Config {
	addr := env("APP_ADDR", "")
	if addr == "" {
		addr = ":" + env("PORT", "8080")
	}
	public := strings.TrimRight(env("PUBLIC_URL", "http://localhost:8080"), "/")
	c := Config{
		Env:                     env("APP_ENV", "development"),
		PublicURL:               public,
		Addr:                    addr,
		StaticDir:               env("STATIC_DIR", "../frontend/dist"),
		DatabaseURL:             env("DATABASE_URL", ""),
		TrustProxy:              envBool("TRUST_PROXY", false),
		CookieSecure:            envBool("COOKIE_SECURE", strings.HasPrefix(public, "https://")),
		FreeDailyDownloads:      envInt("FREE_DAILY_DOWNLOADS", 1),
		FreeDailyDownloadsPerIP: envInt("FREE_DAILY_DOWNLOADS_PER_IP", 3),
		FreeMaxAreaM2:           envFloat("FREE_MAX_AREA_M2", 100),
		DokuClientID:            env("DOKU_CLIENT_ID", ""),
		DokuSecretKey:           env("DOKU_SECRET_KEY", ""),
		DokuEnv:                 env("DOKU_ENV", "sandbox"),
		DokuDueMinutes:          envInt("DOKU_PAYMENT_DUE_MINUTES", 60),
		DokuBaseURLOverride:     env("DOKU_BASE_URL", ""),
		ParcelSourceURL:         env("PARCEL_SOURCE_URL", ""),
		ParcelSourceName:        env("PARCEL_SOURCE_NAME", "Batas persil"),
		ParcelSourceLink:        env("PARCEL_SOURCE_LINK", "https://bhumi.atrbpn.go.id"),
		ParcelMinZoom:           envInt("PARCEL_MIN_ZOOM", 17),
		PolaRuangURL:            env("POLA_RUANG_URL", ""),
		PetaPertanahanURL:       env("PETA_PERTANAHAN_URL", ""),
		ContactEmail:            env("CONTACT_EMAIL", ""),
	}
	return c
}

func (c Config) Production() bool { return c.Env == "production" }

// DokuBaseURL: sandbox (default) atau production.
func (c Config) DokuBaseURL() string {
	if c.DokuBaseURLOverride != "" {
		return c.DokuBaseURLOverride
	}
	if c.DokuEnv == "production" {
		return "https://api.doku.com"
	}
	return "https://api-sandbox.doku.com"
}

// Validate menolak konfigurasi production yang berbahaya.
func (c Config) Validate() error {
	var errs []string
	if c.Production() {
		if c.DatabaseURL == "" {
			errs = append(errs, "DATABASE_URL wajib di production (tanpa database, batas paket gratis tidak berlaku)")
		}
		if !strings.HasPrefix(c.PublicURL, "https://") {
			errs = append(errs, "PUBLIC_URL harus https:// di production")
		}
	}
	if c.FreeDailyDownloads < 0 || c.FreeMaxAreaM2 < 0 {
		errs = append(errs, "FREE_DAILY_DOWNLOADS / FREE_MAX_AREA_M2 tidak boleh negatif")
	}
	if c.ParcelSourceURL != "" && !strings.Contains(c.ParcelSourceURL, "{minx}") {
		errs = append(errs, "PARCEL_SOURCE_URL harus memuat {minx},{miny},{maxx},{maxy}")
	}
	if len(errs) > 0 {
		return errors.New(fmt.Sprint("konfigurasi tidak valid: ", strings.Join(errs, "; ")))
	}
	return nil
}
