// Package clientip: alamat IP klien di belakang nginx host (+ Cloudflare).
// Disalin dari kikiraihan/pancar (internal/httpx) supaya kuota per IP tidak bisa dipalsukan.
package clientip

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// Get: alamat klien. X-Forwarded-For hanya dipercaya bila trustProxy (di belakang nginx).
//
// Header dari klien bisa dipalsukan, jadi rantai kepercayaan dibangun dari hop terdekat:
//  1. Header proxy hanya dibaca bila koneksi datang dari proxy lokal (loopback / jaringan
//     privat Docker), bukan dari internet langsung.
//  2. Alamat yang dilihat nginx host diambil dari X-Real-IP (ditimpa nginx dengan
//     $remote_addr) atau entri TERAKHIR X-Forwarded-For (yang ditambahkan nginx) — bukan
//     entri pertama, karena entri pertama dikirim bebas oleh klien.
//  3. CF-Connecting-IP hanya dipercaya bila hop sebelum nginx memang IP Cloudflare;
//     request yang menembak IP origin langsung tidak bisa memalsukan IP lewat header ini.
func Get(r *http.Request, trustProxy bool) string {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}
	if !trustProxy || !isProxyHop(peer) {
		return peer
	}
	ip := peer
	if v := strings.TrimSpace(r.Header.Get("X-Real-IP")); parseIP(v).IsValid() {
		ip = v
	} else if v := r.Header.Get("X-Forwarded-For"); v != "" {
		parts := strings.Split(v, ",")
		if last := strings.TrimSpace(parts[len(parts)-1]); parseIP(last).IsValid() {
			ip = last
		}
	}
	if isCloudflare(parseIP(ip)) {
		if v := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); parseIP(v).IsValid() {
			return v
		}
	}
	return ip
}

func parseIP(s string) netip.Addr {
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}
	}
	return a.Unmap()
}

// isProxyHop: koneksi dari proxy lokal (nginx host lewat port Docker / loopback).
func isProxyHop(peer string) bool {
	a := parseIP(peer)
	return a.IsValid() && (a.IsLoopback() || a.IsPrivate())
}

// Rentang IP Cloudflare (https://www.cloudflare.com/ips/). Perbarui bila Cloudflare
// mengumumkan rentang baru.
var cloudflareNets = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22", "141.101.64.0/18",
		"108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20", "197.234.240.0/22", "198.41.128.0/17",
		"162.158.0.0/15", "104.16.0.0/13", "104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
		"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32", "2405:8100::/32",
		"2a06:98c0::/29", "2c0f:f248::/32",
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

func isCloudflare(a netip.Addr) bool {
	if !a.IsValid() {
		return false
	}
	for _, p := range cloudflareNets {
		if p.Contains(a) {
			return true
		}
	}
	return false
}
