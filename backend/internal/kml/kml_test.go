package kml

import (
	"archive/zip"
	"bytes"
	"testing"
)

const sampleKML = `<?xml version="1.0" encoding="UTF-8"?>
<kml xmlns="http://www.opengis.net/kml/2.2"><Document><name>Doc</name>
<Placemark><name>Lahan A</name><description><![CDATA[<b>Kebun</b> kopi]]></description>
 <Polygon><outerBoundaryIs><LinearRing><coordinates>
  106.8270,-6.1750,0 106.8279,-6.1750,0 106.8279,-6.1759,0 106.8270,-6.1759,0 106.8270,-6.1750,0
 </coordinates></LinearRing></outerBoundaryIs>
 <innerBoundaryIs><LinearRing><coordinates>106.8273,-6.1753 106.8276,-6.1753 106.8276,-6.1756 106.8273,-6.1753</coordinates></LinearRing></innerBoundaryIs>
 </Polygon></Placemark>
<Placemark><name>Titik</name><Point><coordinates>106.8,-6.1</coordinates></Point></Placemark>
<Placemark><name>Jalur</name><LineString><coordinates>106.80,-6.10 106.81,-6.10 106.81,-6.11 106.80,-6.10</coordinates></LineString></Placemark>
<Placemark><name>Multi</name><MultiGeometry>
 <Polygon><outerBoundaryIs><LinearRing><coordinates>106.0,-6.0 106.1,-6.0 106.1,-6.1 106.0,-6.0</coordinates></LinearRing></outerBoundaryIs></Polygon>
 <Polygon><outerBoundaryIs><LinearRing><coordinates>107.0,-6.0 107.1,-6.0 107.1,-6.1 107.0,-6.0</coordinates></LinearRing></outerBoundaryIs></Polygon>
</MultiGeometry></Placemark>
</Document></kml>`

func TestParse(t *testing.T) {
	r, err := Parse([]byte(sampleKML))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Features) != 3 {
		t.Fatalf("harus 3 feature, dapat %d", len(r.Features))
	}
	a := r.Features[0]
	if a.Name != "Lahan A" || a.Description != "Kebun kopi" {
		t.Fatalf("nama/deskripsi salah: %q %q", a.Name, a.Description)
	}
	if len(a.Polygons) != 1 || len(a.Polygons[0]) != 2 || len(a.Polygons[0][0]) != 5 {
		t.Fatalf("struktur poligon salah: %+v", a.Polygons)
	}
	if r.Features[1].Name != "Jalur" || len(r.Features[2].Polygons) != 2 {
		t.Fatalf("linestring/multigeometry salah: %+v", r.Features)
	}
	if len(r.Warnings) != 2 {
		t.Fatalf("warning: %v", r.Warnings)
	}
}

func TestKMZ(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("doc.kml")
	_, _ = w.Write([]byte(sampleKML))
	_ = zw.Close()
	r, err := ParseKMZ(buf.Bytes())
	if err != nil || len(r.Features) != 3 {
		t.Fatalf("kmz gagal: %v", err)
	}
}

func TestNoPolygon(t *testing.T) {
	if _, err := Parse([]byte(`<kml><Placemark><Point><coordinates>1,2</coordinates></Point></Placemark></kml>`)); err == nil {
		t.Fatal("harus error bila tanpa poligon")
	}
}
