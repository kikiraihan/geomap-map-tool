package kml

import (
	"bytes"
	"encoding/xml"
	"strconv"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/geo"
)

// Write membuat dokumen KML (lon,lat WGS 84) dari feature. Sebelumnya dibuat di browser
// (frontend/src/lib/export.js); dipindah ke server supaya ikut batas paket gratis.
func Write(features []geo.Feature, docName string) []byte {
	var b bytes.Buffer
	esc := func(s string) string {
		var e bytes.Buffer
		_ = xml.EscapeText(&e, []byte(s))
		return e.String()
	}
	ring := func(r geo.Ring) string {
		var s bytes.Buffer
		for i, p := range r {
			if i > 0 {
				s.WriteByte(' ')
			}
			s.WriteString(strconv.FormatFloat(p[0], 'f', -1, 64))
			s.WriteByte(',')
			s.WriteString(strconv.FormatFloat(p[1], 'f', -1, 64))
			s.WriteString(",0")
		}
		return s.String()
	}
	poly := func(p geo.Polygon) string {
		var s bytes.Buffer
		s.WriteString("<Polygon>")
		for i, r := range p {
			tag := "innerBoundaryIs"
			if i == 0 {
				tag = "outerBoundaryIs"
			}
			s.WriteString("<" + tag + "><LinearRing><coordinates>" + ring(r) + "</coordinates></LinearRing></" + tag + ">")
		}
		s.WriteString("</Polygon>")
		return s.String()
	}
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<kml xmlns="http://www.opengis.net/kml/2.2"><Document><name>` + esc(docName) + "</name>\n")
	b.WriteString(`<Style id="poly"><LineStyle><color>ff00a5ff</color><width>2</width></LineStyle><PolyStyle><color>4000a5ff</color></PolyStyle></Style>` + "\n")
	for _, f := range features {
		b.WriteString("<Placemark><name>" + esc(f.Name) + "</name><description>" + esc(f.Description) + "</description><styleUrl>#poly</styleUrl>")
		if len(f.Polygons) == 1 {
			b.WriteString(poly(f.Polygons[0]))
		} else {
			b.WriteString("<MultiGeometry>")
			for _, p := range f.Polygons {
				b.WriteString(poly(p))
			}
			b.WriteString("</MultiGeometry>")
		}
		b.WriteString("</Placemark>\n")
	}
	b.WriteString("</Document></kml>")
	return b.Bytes()
}
