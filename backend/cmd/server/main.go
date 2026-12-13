// Command server menjalankan GeoMap Polygon Tool (API + frontend statis).
//
// Perintah:
//
//	geomap [-addr :8080] [-static dir]      jalankan server (default)
//	geomap migrate                           jalankan migrasi database saja
//	geomap user:grant EMAIL JAM [catatan]   beri akses penuh manual (mis. 24 = 1 hari)
//	geomap user:password EMAIL PASSWORD      ganti password pengguna (belum ada reset via email)
//	geomap plan:list                         daftar paket
//	geomap plan:price KODE HARGA             ubah harga paket (daily | weekly | monthly)
//	geomap admin:create EMAIL PASSWORD [peran]  buat/perbarui akun dashboard admin (/admin)
//	                                         peran: superadmin (default) | finance | support
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/admin"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/api"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/billing"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/config"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/db"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/parcels"
	"github.com/kikiraihan/geomap-map-tool/backend/internal/settings"
)

func main() {
	cfg := config.Load()
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		if err := runCommand(cfg, os.Args[1], os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}

	defAddr := cfg.Addr
	defStatic := cfg.StaticDir
	addr := flag.String("addr", defAddr, "alamat listen HTTP")
	static := flag.String("static", defStatic, "folder build frontend (kosongkan untuk API saja)")
	flag.Parse()

	if err := cfg.Validate(); err != nil {
		log.Fatal(err)
	}
	if *static != "" {
		if _, err := os.Stat(*static); err != nil {
			log.Printf("peringatan: folder static %q tidak ditemukan, hanya API yang aktif", *static)
			*static = ""
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	server := &api.Server{StaticDir: *static}
	pp := parcels.New(cfg.ParcelSourceURL)
	var bill *billing.Service
	var adm *admin.Service
	// Pengaturan dinamis: tanpa database hanya nilai .env.
	st := settings.New(nil, cfg)
	if cfg.DatabaseURL != "" {
		conn, err := db.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Fatal(err)
		}
		defer conn.Close()
		if err := db.Migrate(ctx, conn); err != nil {
			log.Fatal(err)
		}
		bill = billing.New(conn, cfg)
		st = bill.Settings
		if err := st.Reload(ctx); err != nil {
			log.Fatal(err)
		}
		adm = admin.New(conn, cfg, bill)
		server.Gate = bill
		server.Middleware = bill.Middleware
		server.Ready = conn.PingContext
		go bill.RunReconciler(ctx)
		if !bill.Doku.Configured() {
			log.Printf("peringatan: DOKU_CLIENT_ID/DOKU_SECRET_KEY kosong — pembelian Akses Penuh nonaktif")
		}
	} else {
		log.Printf("peringatan: DATABASE_URL kosong — mode pengembangan TANPA akun & batas paket gratis")
	}
	// URL sumber persil bisa diganti dari dashboard admin → Pengaturan.
	pp.URLFunc = func() string { return st.Get().ParcelSourceURL }
	server.Routes = func(mux *http.ServeMux) {
		mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, _ *http.Request) {
			v := st.Get()
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"accounts": bill != nil,
				"free":     map[string]any{"daily_downloads": v.FreeDailyDownloads, "max_area_m2": v.FreeMaxAreaM2},
				"parcels": map[string]any{"enabled": pp.Enabled(), "name": v.ParcelSourceName, "link": v.ParcelSourceLink,
					"min_zoom": v.ParcelMinZoom, "tile_deg": parcels.MaxSpanDeg},
				"layers":        map[string]any{"pola_ruang": v.PolaRuangURL, "peta_pertanahan": v.PetaPertanahanURL},
				"contact_email": v.ContactEmail,
				"announcement":  v.Announcement,
			})
		})
		pp.Routes(mux)
		if bill != nil {
			bill.Routes(mux)
		}
		if adm != nil {
			adm.Routes(mux)
		}
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()
	log.Printf("GeoMap Polygon Tool berjalan di %s (static: %q, env: %s)", *addr, *static, cfg.Env)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func runCommand(cfg config.Config, cmd string, args []string) error {
	if cfg.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL kosong")
	}
	ctx := context.Background()
	conn, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := db.Migrate(ctx, conn); err != nil {
		return err
	}
	switch cmd {
	case "migrate":
		fmt.Println("migrasi selesai")
	case "user:grant":
		if len(args) < 2 {
			return fmt.Errorf("pemakaian: user:grant EMAIL JAM [catatan]")
		}
		hours, err := strconv.Atoi(args[1])
		if err != nil {
			return fmt.Errorf("JAM harus angka")
		}
		note := strings.Join(args[2:], " ")
		if note == "" {
			note = "manual (CLI)"
		}
		until, err := billing.Grant(ctx, conn, args[0], hours, note)
		if err != nil {
			return err
		}
		fmt.Printf("akses penuh %s aktif sampai %s\n", args[0], until.In(billing.WIB).Format("2006-01-02 15:04 WIB"))
	case "user:password":
		if len(args) != 2 {
			return fmt.Errorf("pemakaian: user:password EMAIL PASSWORD")
		}
		if err := billing.SetPassword(ctx, conn, args[0], args[1]); err != nil {
			return err
		}
		fmt.Println("password diganti; semua sesi login pengguna ini dihapus")
	case "plan:list":
		return listPlans(ctx, conn)
	case "plan:price":
		if len(args) != 2 {
			return fmt.Errorf("pemakaian: plan:price KODE HARGA")
		}
		price, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || price <= 0 {
			return fmt.Errorf("HARGA harus angka > 0")
		}
		res, err := conn.ExecContext(ctx, `UPDATE plans SET price=$2 WHERE code=$1`, args[0], price)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("paket %q tidak ada", args[0])
		}
		return listPlans(ctx, conn)
	case "admin:create":
		if len(args) < 2 || len(args) > 3 {
			return fmt.Errorf("pemakaian: admin:create EMAIL PASSWORD [superadmin|finance|support]")
		}
		role := "superadmin"
		if len(args) == 3 {
			role = args[2]
		}
		created, err := admin.CreateAdmin(ctx, conn, args[0], args[1], role)
		if err != nil {
			return err
		}
		if created {
			fmt.Printf("admin %s (%s) dibuat — masuk di %s/admin\n", args[0], role, cfg.PublicURL)
		} else {
			fmt.Printf("admin %s diperbarui (password & peran %s, akun aktif, sesi lama dihapus)\n", args[0], role)
		}
	default:
		return fmt.Errorf("perintah tidak dikenal: %s", cmd)
	}
	return nil
}

func listPlans(ctx context.Context, conn *sql.DB) error {
	rows, err := conn.QueryContext(ctx, `SELECT code, name, price, duration_hours, popular, active FROM plans ORDER BY sort`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var code, name string
		var price int64
		var hours int
		var pop, active bool
		rows.Scan(&code, &name, &price, &hours, &pop, &active)
		fmt.Printf("%-8s %-28s Rp %-9d %4d jam populer=%-5v aktif=%v\n", code, name, price, hours, pop, active)
	}
	return rows.Err()
}
