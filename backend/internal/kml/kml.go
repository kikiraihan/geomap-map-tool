// Package kml mem-parsing KML / KMZ (Google Earth, Google My Maps) menjadi poligon.
package kml

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/geo"
)

// Result hasil parsing.
type Result struct {
	Features []geo.Feature
	Warnings []string
}

// ParseKMZ membuka arsip KMZ dan mem-parsing KML utama di dalamnya.
func ParseKMZ(data []byte) (*Result, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("KMZ tidak valid: %w", err)
	}
	var pick *zip.File
	for _, f := range zr.File {
		if strings.EqualFold(path.Ext(f.Name), ".kml") {
			if pick == nil || strings.EqualFold(path.Base(f.Name), "doc.kml") {
				pick = f
			}
		}
	}
	if pick == nil {
		return nil, errors.New("tidak ada file .kml di dalam KMZ")
	}
	rc, err := pick.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, 100<<20))
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// Parse membaca dokumen KML. Placemark dengan Polygon / MultiGeometry diambil;
// LineString tertutup dikonversi menjadi poligon (dengan peringatan).
func Parse(data []byte) (*Result, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }

	res := &Result{}
	var stack []string
	var cur *geo.Feature
	var curPoly geo.Polygon
	var text strings.Builder
	skippedPoints, skippedLines := 0, 0

	flushPoly := func() {
		if cur != nil && len(curPoly) > 0 {
			cur.Polygons = append(cur.Polygons, curPoly)
		}
		curPoly = nil
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("KML tidak valid: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := t.Name.Local
			stack = append(stack, name)
			text.Reset()
			switch name {
			case "Placemark":
				cur = &geo.Feature{Props: map[string]any{}}
			case "Polygon":
				flushPoly()
				curPoly = geo.Polygon{}
			case "Point":
				if cur != nil {
					skippedPoints++
				}
			}
		case xml.CharData:
			text.Write(t)
		case xml.EndElement:
			name := t.Name.Local
			parent := ""
			if len(stack) >= 2 {
				parent = stack[len(stack)-2]
			}
			switch {
			case name == "name" && parent == "Placemark" && cur != nil:
				cur.Name = strings.TrimSpace(text.String())
			case name == "description" && parent == "Placemark" && cur != nil:
				cur.Description = strings.TrimSpace(stripTags(text.String()))
			case name == "coordinates" && cur != nil:
				ring := parseCoords(text.String())
				switch {
				case contains(stack, "outerBoundaryIs"):
					curPoly = append(geo.Polygon{ring}, curPoly...)
				case contains(stack, "innerBoundaryIs"):
					curPoly = append(curPoly, ring)
				case parent == "LineString" || parent == "LinearRing":
					if len(ring) >= 4 && ring[0] == ring[len(ring)-1] {
						cur.Polygons = append(cur.Polygons, geo.Polygon{ring})
						res.Warnings = append(res.Warnings, fmt.Sprintf("Garis tertutup %q dikonversi menjadi poligon.", cur.Name))
					} else {
						skippedLines++
					}
				}
			case name == "Polygon":
				flushPoly()
			case name == "Placemark":
				if cur != nil && len(cur.Polygons) > 0 {
					if cur.Name == "" {
						cur.Name = fmt.Sprintf("Poligon %d", len(res.Features)+1)
					}
					res.Features = append(res.Features, *cur)
				}
				cur = nil
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			text.Reset()
		}
	}
	if skippedPoints > 0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("%d titik (Point) diabaikan karena bukan poligon.", skippedPoints))
	}
	if skippedLines > 0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("%d garis terbuka (LineString) diabaikan karena bukan poligon.", skippedLines))
	}
	if len(res.Features) == 0 {
		return res, errors.New("tidak ditemukan poligon di dalam file KML")
	}
	return res, nil
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// parseCoords mem-parsing "lon,lat[,alt] lon,lat[,alt] ...".
func parseCoords(s string) geo.Ring {
	var r geo.Ring
	for _, tup := range strings.Fields(s) {
		parts := strings.Split(tup, ",")
		if len(parts) < 2 {
			continue
		}
		lon, e1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		lat, e2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if e1 != nil || e2 != nil {
			continue
		}
		r = append(r, geo.Point{lon, lat})
	}
	return r
}

func stripTags(s string) string {
	var b strings.Builder
	in := false
	for _, c := range s {
		switch {
		case c == '<':
			in = true
		case c == '>':
			in = false
			b.WriteRune(' ')
		case !in:
			b.WriteRune(c)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
