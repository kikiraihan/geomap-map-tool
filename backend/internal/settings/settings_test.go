package settings

import "testing"

func TestValidLayerURL(t *testing.T) {
	ok := []string{
		"",
		"https://geoservices.big.go.id/rbi/rest/services/BASEMAP/Rupabumi_Indonesia/MapServer/tile/{z}/{y}/{x}",
		"https://{s}.example.com/{z}/{x}/{y}.png",
		"https://example.go.id/geoserver/wms?service=WMS&LAYERS=ws:pola_ruang",
	}
	for _, u := range ok {
		if err := validLayerURL(u); err != nil {
			t.Errorf("%q harus valid: %v", u, err)
		}
	}
	bad := []string{
		"ftp://example.com/{z}/{x}/{y}",
		"https://example.com/peta.png",
		"javascript:alert(1)//{z}{x}{y}",
		"https://example.com/wms?service=WMS",
	}
	for _, u := range bad {
		if err := validLayerURL(u); err == nil {
			t.Errorf("%q harus ditolak", u)
		}
	}
}
