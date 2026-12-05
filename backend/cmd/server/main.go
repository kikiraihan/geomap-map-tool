// Command server menjalankan GeoMap Polygon Tool (API + frontend statis).
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/api"
)

func main() {
	defAddr := ":8080"
	if p := os.Getenv("PORT"); p != "" {
		defAddr = ":" + p
	}
	defStatic := os.Getenv("STATIC_DIR")
	if defStatic == "" {
		defStatic = "../frontend/dist"
	}
	addr := flag.String("addr", defAddr, "alamat listen HTTP")
	static := flag.String("static", defStatic, "folder build frontend (kosongkan untuk API saja)")
	flag.Parse()

	if *static != "" {
		if _, err := os.Stat(*static); err != nil {
			log.Printf("peringatan: folder static %q tidak ditemukan, hanya API yang aktif", *static)
			*static = ""
		}
	}
	srv := &http.Server{
		Addr:              *addr,
		Handler:           (&api.Server{StaticDir: *static}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
	}
	log.Printf("GeoMap Polygon Tool berjalan di %s (static: %q)", *addr, *static)
	log.Fatal(srv.ListenAndServe())
}
