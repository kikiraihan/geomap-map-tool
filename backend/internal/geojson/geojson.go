// Package geojson mengonversi GeoJSON <-> geo.Feature (hanya Polygon / MultiPolygon).
package geojson

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/geo"
)

// Geometry GeoJSON.
type Geometry struct {
	Type        string          `json:"type"`
	Coordinates json.RawMessage `json:"coordinates,omitempty"`
	Geometries  []Geometry      `json:"geometries,omitempty"`
}

// Feature GeoJSON.
type Feature struct {
	Type       string         `json:"type"`
	ID         any            `json:"id,omitempty"`
	Geometry   *Geometry      `json:"geometry"`
	Properties map[string]any `json:"properties"`
}

// FeatureCollection GeoJSON.
type FeatureCollection struct {
	Type     string    `json:"type"`
	Features []Feature `json:"features"`
}

// Parse menerima FeatureCollection, Feature, atau Geometry. Mengembalikan
// feature poligon dan daftar peringatan (mis. geometri non-poligon diabaikan).
func Parse(data []byte) ([]geo.Feature, []string, error) {
	var probe struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, nil, fmt.Errorf("GeoJSON tidak valid: %w", err)
	}
	var feats []Feature
	switch probe.Type {
	case "FeatureCollection":
		var fc FeatureCollection
		if err := json.Unmarshal(data, &fc); err != nil {
			return nil, nil, fmt.Errorf("GeoJSON tidak valid: %w", err)
		}
		feats = fc.Features
	case "Feature":
		var f Feature
		if err := json.Unmarshal(data, &f); err != nil {
			return nil, nil, fmt.Errorf("GeoJSON tidak valid: %w", err)
		}
		feats = []Feature{f}
	case "Polygon", "MultiPolygon", "GeometryCollection":
		var g Geometry
		if err := json.Unmarshal(data, &g); err != nil {
			return nil, nil, fmt.Errorf("GeoJSON tidak valid: %w", err)
		}
		feats = []Feature{{Type: "Feature", Geometry: &g}}
	default:
		return nil, nil, fmt.Errorf("tipe GeoJSON %q tidak didukung", probe.Type)
	}

	var out []geo.Feature
	var warns []string
	skipped := 0
	for i, f := range feats {
		if f.Geometry == nil {
			skipped++
			continue
		}
		polys, err := geometryPolygons(*f.Geometry)
		if err != nil {
			return nil, nil, fmt.Errorf("fitur #%d: %w", i+1, err)
		}
		if len(polys) == 0 {
			skipped++
			continue
		}
		gf := geo.Feature{Polygons: polys, Props: f.Properties}
		gf.Name = firstString(f.Properties, "name", "nama", "NAMA", "Name", "NAME")
		gf.Description = firstString(f.Properties, "description", "keterangan", "ket", "KET", "KETERANGAN", "Description")
		out = append(out, gf)
	}
	if skipped > 0 {
		warns = append(warns, fmt.Sprintf("%d fitur non-poligon diabaikan.", skipped))
	}
	return out, warns, nil
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

func geometryPolygons(g Geometry) ([]geo.Polygon, error) {
	switch g.Type {
	case "Polygon":
		var c [][][]float64
		if err := json.Unmarshal(g.Coordinates, &c); err != nil {
			return nil, errors.New("koordinat Polygon tidak valid")
		}
		return []geo.Polygon{toPolygon(c)}, nil
	case "MultiPolygon":
		var c [][][][]float64
		if err := json.Unmarshal(g.Coordinates, &c); err != nil {
			return nil, errors.New("koordinat MultiPolygon tidak valid")
		}
		out := make([]geo.Polygon, 0, len(c))
		for _, p := range c {
			out = append(out, toPolygon(p))
		}
		return out, nil
	case "GeometryCollection":
		var out []geo.Polygon
		for _, sub := range g.Geometries {
			p, err := geometryPolygons(sub)
			if err != nil {
				return nil, err
			}
			out = append(out, p...)
		}
		return out, nil
	}
	return nil, nil
}

func toPolygon(c [][][]float64) geo.Polygon {
	p := make(geo.Polygon, 0, len(c))
	for _, r := range c {
		ring := make(geo.Ring, 0, len(r))
		for _, pt := range r {
			if len(pt) >= 2 {
				ring = append(ring, geo.Point{pt[0], pt[1]})
			}
		}
		p = append(p, ring)
	}
	return p
}

// FromFeatures membuat FeatureCollection dari feature lon/lat.
func FromFeatures(fs []geo.Feature) FeatureCollection {
	fc := FeatureCollection{Type: "FeatureCollection", Features: []Feature{}}
	for _, f := range fs {
		var coords any
		typ := "Polygon"
		if len(f.Polygons) == 1 {
			coords = polyCoords(f.Polygons[0])
		} else {
			typ = "MultiPolygon"
			mp := make([][][][2]float64, len(f.Polygons))
			for i, p := range f.Polygons {
				mp[i] = polyCoords(p)
			}
			coords = mp
		}
		raw, _ := json.Marshal(coords)
		props := map[string]any{}
		for k, v := range f.Props {
			props[k] = v
		}
		props["name"] = f.Name
		props["description"] = f.Description
		fc.Features = append(fc.Features, Feature{Type: "Feature", Geometry: &Geometry{Type: typ, Coordinates: raw}, Properties: props})
	}
	return fc
}

func polyCoords(p geo.Polygon) [][][2]float64 {
	out := make([][][2]float64, len(p))
	for i, r := range p {
		out[i] = make([][2]float64, len(r))
		for j, pt := range r {
			out[i][j] = [2]float64(pt)
		}
	}
	return out
}
