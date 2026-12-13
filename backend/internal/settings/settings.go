// Package settings: pengaturan yang bisa diubah dari dashboard admin tanpa deploy ulang.
//
// Nilai disimpan di tabel app_settings (key → JSON). Key yang belum pernah disimpan memakai
// nilai dari .env (config.Config), jadi .env tetap berlaku sebagai bawaan.
package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/config"
)

// Values pengaturan aktif.
type Values struct {
	FreeDailyDownloads      int     `json:"free_daily_downloads"`
	FreeDailyDownloadsPerIP int     `json:"free_daily_downloads_per_ip"`
	FreeMaxAreaM2           float64 `json:"free_max_area_m2"`
	PaymentsEnabled         bool    `json:"payments_enabled"` // saklar darurat: tutup pembelian sementara
	ParcelSourceURL         string  `json:"parcel_source_url"`
	ParcelSourceName        string  `json:"parcel_source_name"`
	ParcelSourceLink        string  `json:"parcel_source_link"`
	ParcelMinZoom           int     `json:"parcel_min_zoom"`
	PolaRuangURL            string  `json:"pola_ruang_url"`      // tile XYZ / WMS lapisan Pola Ruang
	PetaPertanahanURL       string  `json:"peta_pertanahan_url"` // tile XYZ / WMS Peta Dasar Pertanahan
	ContactEmail            string  `json:"contact_email"`
	Announcement            string  `json:"announcement"` // banner di atas situs (kosong = tidak tampil)
}

// Keys yang boleh disimpan (urutan = urutan di dashboard).
var Keys = []string{
	"free_daily_downloads", "free_daily_downloads_per_ip", "free_max_area_m2", "payments_enabled",
	"parcel_source_url", "parcel_source_name", "parcel_source_link", "parcel_min_zoom",
	"pola_ruang_url", "peta_pertanahan_url",
	"contact_email", "announcement",
}

func Defaults(c config.Config) Values {
	return Values{
		FreeDailyDownloads:      c.FreeDailyDownloads,
		FreeDailyDownloadsPerIP: c.FreeDailyDownloadsPerIP,
		FreeMaxAreaM2:           c.FreeMaxAreaM2,
		PaymentsEnabled:         true,
		ParcelSourceURL:         c.ParcelSourceURL,
		ParcelSourceName:        c.ParcelSourceName,
		ParcelSourceLink:        c.ParcelSourceLink,
		ParcelMinZoom:           c.ParcelMinZoom,
		PolaRuangURL:            c.PolaRuangURL,
		PetaPertanahanURL:       c.PetaPertanahanURL,
		ContactEmail:            c.ContactEmail,
	}
}

type Store struct {
	DB       *sql.DB // nil = hanya nilai .env (mode pengembangan)
	defaults Values

	mu       sync.RWMutex
	cur      Values
	overrode map[string]bool
	loadedAt time.Time
}

func New(db *sql.DB, c config.Config) *Store {
	d := Defaults(c)
	return &Store{DB: db, defaults: d, cur: d, overrode: map[string]bool{}}
}

// Get: nilai aktif (cache 30 detik, supaya perubahan langsung lewat psql juga terbaca).
func (s *Store) Get() Values {
	if s == nil {
		return Values{}
	}
	s.mu.RLock()
	v, fresh := s.cur, time.Since(s.loadedAt) < 30*time.Second
	s.mu.RUnlock()
	if fresh || s.DB == nil {
		return v
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.Reload(ctx); err != nil {
		return v
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cur
}

// Overridden: key yang nilainya berasal dari dashboard (bukan .env).
func (s *Store) Overridden() map[string]bool {
	s.Get()
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := map[string]bool{}
	for k, v := range s.overrode {
		out[k] = v
	}
	return out
}

func (s *Store) DefaultValues() Values { return s.defaults }

func (s *Store) Reload(ctx context.Context) error {
	if s.DB == nil {
		return nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT key, value FROM app_settings`)
	if err != nil {
		return err
	}
	defer rows.Close()
	m := map[string]json.RawMessage{}
	for rows.Next() {
		var k string
		var v []byte
		if err := rows.Scan(&k, &v); err != nil {
			return err
		}
		m[k] = v
	}
	if err := rows.Err(); err != nil {
		return err
	}
	v, over := merge(s.defaults, m)
	s.mu.Lock()
	s.cur, s.overrode, s.loadedAt = v, over, time.Now()
	s.mu.Unlock()
	return nil
}

// merge menimpa nilai bawaan dengan nilai tersimpan (lewat JSON supaya tipe tetap benar).
func merge(def Values, saved map[string]json.RawMessage) (Values, map[string]bool) {
	base, _ := json.Marshal(def)
	var all map[string]json.RawMessage
	json.Unmarshal(base, &all)
	over := map[string]bool{}
	for k, v := range saved {
		if _, ok := all[k]; ok {
			all[k] = v
			over[k] = true
		}
	}
	raw, _ := json.Marshal(all)
	out := def
	if err := json.Unmarshal(raw, &out); err != nil {
		return def, map[string]bool{}
	}
	return out, over
}

// Validate memeriksa nilai sebelum disimpan.
func Validate(v Values) error {
	var errs []string
	if v.FreeDailyDownloads < 0 || v.FreeDailyDownloads > 1000 {
		errs = append(errs, "download gratis per hari 0–1000")
	}
	if v.FreeDailyDownloadsPerIP < 0 || v.FreeDailyDownloadsPerIP > 10000 {
		errs = append(errs, "batas per IP 0–10000 (0 = mati)")
	}
	if v.FreeMaxAreaM2 < 0 || v.FreeMaxAreaM2 > 1e12 {
		errs = append(errs, "luas maksimal gratis tidak valid")
	}
	if v.ParcelSourceURL != "" {
		u, err := url.Parse(v.ParcelSourceURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			errs = append(errs, "URL sumber persil harus http(s)://")
		}
		for _, p := range []string{"{minx}", "{miny}", "{maxx}", "{maxy}"} {
			if !strings.Contains(v.ParcelSourceURL, p) {
				errs = append(errs, "URL sumber persil wajib memuat {minx},{miny},{maxx},{maxy}")
				break
			}
		}
	}
	if v.ParcelSourceLink != "" && !strings.HasPrefix(v.ParcelSourceLink, "http") {
		errs = append(errs, "tautan sumber persil harus http(s)://")
	}
	if v.ParcelMinZoom < 12 || v.ParcelMinZoom > 21 {
		errs = append(errs, "zoom minimal persil 12–21")
	}
	for _, l := range []struct{ name, url string }{{"Pola Ruang", v.PolaRuangURL}, {"Peta Dasar Pertanahan", v.PetaPertanahanURL}} {
		if err := validLayerURL(l.url); err != nil {
			errs = append(errs, "URL "+l.name+": "+err.Error())
		}
	}
	if v.ContactEmail != "" && !strings.Contains(v.ContactEmail, "@") {
		errs = append(errs, "email kontak tidak valid")
	}
	if len([]rune(v.Announcement)) > 300 || len(v.ParcelSourceName) > 60 || len(v.ParcelSourceURL) > 1000 {
		errs = append(errs, "teks terlalu panjang (pengumuman maks 300 karakter)")
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// Save menyimpan key yang ada di patch (JSON parsial). reset = key dihapus (kembali ke .env).
func (s *Store) Save(ctx context.Context, patch map[string]json.RawMessage, reset []string, adminID int64) (Values, error) {
	if s.DB == nil {
		return Values{}, errors.New("database tidak aktif")
	}
	allowed := map[string]bool{}
	for _, k := range Keys {
		allowed[k] = true
	}
	cur := s.Get()
	s.mu.RLock()
	over := map[string]bool{}
	for k, v := range s.overrode {
		over[k] = v
	}
	s.mu.RUnlock()
	// Simulasikan hasil akhir untuk divalidasi sebelum menulis.
	saved := map[string]json.RawMessage{}
	curRaw, _ := json.Marshal(cur)
	var curMap map[string]json.RawMessage
	json.Unmarshal(curRaw, &curMap)
	for k := range over {
		saved[k] = curMap[k]
	}
	for _, k := range reset {
		if !allowed[k] {
			return Values{}, fmt.Errorf("pengaturan %q tidak dikenal", k)
		}
		delete(saved, k)
	}
	for k, v := range patch {
		if !allowed[k] {
			return Values{}, fmt.Errorf("pengaturan %q tidak dikenal", k)
		}
		saved[k] = v
	}
	// Tipe salah (mis. teks untuk angka) membuat merge kembali ke bawaan → cek per key.
	for k, v := range patch {
		if _, ok := merge(s.defaults, map[string]json.RawMessage{k: v}); !ok[k] {
			return Values{}, fmt.Errorf("nilai %q tidak valid", k)
		}
	}
	next, _ := merge(s.defaults, saved)
	if err := Validate(next); err != nil {
		return Values{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Values{}, err
	}
	defer tx.Rollback()
	for _, k := range reset {
		if _, err := tx.ExecContext(ctx, `DELETE FROM app_settings WHERE key=$1`, k); err != nil {
			return Values{}, err
		}
	}
	for k, v := range patch {
		if _, err := tx.ExecContext(ctx, `INSERT INTO app_settings(key, value, updated_at, updated_by) VALUES($1,$2,now(),$3)
			ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=now(), updated_by=EXCLUDED.updated_by`,
			k, []byte(v), adminID); err != nil {
			return Values{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Values{}, err
	}
	if err := s.Reload(ctx); err != nil {
		return Values{}, err
	}
	return s.Get(), nil
}

// validLayerURL: kosong, tile XYZ ({z},{x},{y}), atau WMS (parameter layers=…). Hanya http(s).
func validLayerURL(raw string) error {
	if raw == "" {
		return nil
	}
	if len(raw) > 1000 {
		return errors.New("terlalu panjang")
	}
	u, err := url.Parse(strings.NewReplacer("{z}", "0", "{x}", "0", "{y}", "0", "{s}", "a").Replace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("harus http(s)://")
	}
	if strings.Contains(raw, "{z}") && strings.Contains(raw, "{x}") && strings.Contains(raw, "{y}") {
		return nil
	}
	for k := range u.Query() {
		if strings.EqualFold(k, "layers") {
			return nil
		}
	}
	return errors.New("wajib memuat {z},{x},{y} (tile XYZ) atau parameter layers= (WMS)")
}
