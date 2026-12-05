package shapefile

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strings"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/geo"
)

// ReadZip membaca shapefile poligon di dalam zip dan mengembalikan feature lon/lat WGS 84.
// Bila .prj berisi Mercator (atau koordinat jelas dalam meter), koordinat dikonversi balik.
func ReadZip(data []byte) ([]geo.Feature, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("zip tidak valid: %w", err)
	}
	files := map[string][]byte{}
	var base string
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || strings.HasPrefix(path.Base(f.Name), "._") {
			continue
		}
		if strings.ToLower(path.Ext(f.Name)) == ".shp" && base == "" {
			base = strings.TrimSuffix(f.Name, path.Ext(f.Name))
		}
	}
	if base == "" {
		return nil, errors.New("file .shp tidak ditemukan di dalam zip")
	}
	for _, f := range zr.File {
		name := f.Name
		if !strings.EqualFold(strings.TrimSuffix(name, path.Ext(name)), base) {
			continue
		}
		if f.UncompressedSize64 > 200<<20 {
			return nil, errors.New("file di dalam zip terlalu besar")
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(rc, 200<<20))
		rc.Close()
		if err != nil {
			return nil, err
		}
		files[strings.ToLower(path.Ext(name))] = b
	}
	return Read(files[".shp"], files[".dbf"], string(files[".prj"]))
}

// Read membaca isi .shp (+ .dbf opsional) dan mengembalikan feature lon/lat.
func Read(shp, dbf []byte, prj string) ([]geo.Feature, error) {
	if len(shp) < headerBytes {
		return nil, errors.New("file .shp terlalu pendek")
	}
	if binary.BigEndian.Uint32(shp[0:4]) != fileCode {
		return nil, errors.New("file .shp tidak valid (file code salah)")
	}
	st := int32(binary.LittleEndian.Uint32(shp[32:36]))
	if st != 5 && st != 15 && st != 25 {
		return nil, fmt.Errorf("tipe shapefile %d bukan Polygon (hanya Polygon yang didukung)", st)
	}
	attrs, _ := readDBF(dbf)

	var feats []geo.Feature
	pos := headerBytes
	idx := 0
	for pos+8 <= len(shp) {
		clen := int(binary.BigEndian.Uint32(shp[pos+4:pos+8])) * 2
		start := pos + 8
		end := start + clen
		if end > len(shp) {
			return nil, errors.New("record .shp terpotong")
		}
		rec := shp[start:end]
		pos = end
		if len(rec) < 4 {
			continue
		}
		rt := int32(binary.LittleEndian.Uint32(rec[0:4]))
		f := geo.Feature{Props: map[string]any{}}
		if rt != 0 { // 0 = null shape
			if len(rec) < 44 {
				return nil, errors.New("record poligon tidak valid")
			}
			np := int(binary.LittleEndian.Uint32(rec[36:40]))
			nPts := int(binary.LittleEndian.Uint32(rec[40:44]))
			need := 44 + np*4 + nPts*16
			if np < 0 || nPts < 0 || need > len(rec) {
				return nil, errors.New("record poligon tidak valid")
			}
			parts := make([]int, np)
			for i := 0; i < np; i++ {
				parts[i] = int(binary.LittleEndian.Uint32(rec[44+i*4:]))
			}
			pb := 44 + np*4
			pts := make([]geo.Point, nPts)
			for i := 0; i < nPts; i++ {
				o := pb + i*16
				pts[i] = geo.Point{
					math.Float64frombits(binary.LittleEndian.Uint64(rec[o:])),
					math.Float64frombits(binary.LittleEndian.Uint64(rec[o+8:])),
				}
			}
			var rings []geo.Ring
			for i := 0; i < np; i++ {
				s, e := parts[i], nPts
				if i+1 < np {
					e = parts[i+1]
				}
				if s < 0 || s > e || e > nPts {
					return nil, errors.New("indeks part tidak valid")
				}
				rings = append(rings, geo.Ring(pts[s:e]))
			}
			f.Polygons = groupRings(rings)
		}
		if idx < len(attrs) {
			for k, v := range attrs[idx] {
				f.Props[k] = v
				switch strings.ToUpper(k) {
				case "NAMA", "NAME", "NAMA_LOK", "LOKASI":
					if f.Name == "" {
						f.Name = v
					}
				case "KET", "KETERANGAN", "DESC", "DESCRIPTIO":
					if f.Description == "" {
						f.Description = v
					}
				}
			}
		}
		idx++
		if len(f.Polygons) > 0 {
			feats = append(feats, f)
		}
	}

	// deteksi CRS
	mercator := strings.Contains(strings.ToLower(prj), "mercator")
	if !mercator && prj == "" {
		for _, f := range feats {
			b := f.Bounds()
			if math.Abs(b[0]) > 180 || math.Abs(b[2]) > 180 || math.Abs(b[1]) > 90 || math.Abs(b[3]) > 90 {
				mercator = true
				break
			}
		}
	}
	if prj != "" && !mercator && strings.HasPrefix(strings.ToUpper(strings.TrimSpace(prj)), "PROJCS") {
		return nil, errors.New("proyeksi shapefile tidak didukung (hanya WGS 84 geografis atau Web Mercator). Proyeksi saat ini: " + firstName(prj))
	}
	if mercator {
		for i := range feats {
			feats[i] = geo.TransformFeature(feats[i], geo.FromMercator)
		}
	}
	return feats, nil
}

func firstName(prj string) string {
	i := strings.Index(prj, "\"")
	if i < 0 {
		return prj
	}
	j := strings.Index(prj[i+1:], "\"")
	if j < 0 {
		return prj
	}
	return prj[i+1 : i+1+j]
}

// groupRings: ring CW = batas luar baru, ring CCW = lubang dari batas luar yang memuatnya.
func groupRings(rings []geo.Ring) []geo.Polygon {
	var polys []geo.Polygon
	var holes []geo.Ring
	for _, r := range rings {
		if len(r) < 4 {
			continue
		}
		if geo.IsClockwise(r) {
			polys = append(polys, geo.Polygon{r})
		} else {
			holes = append(holes, r)
		}
	}
	for _, h := range holes {
		placed := false
		for i := range polys {
			if geo.PointInRing(h[0], polys[i][0]) {
				polys[i] = append(polys[i], h)
				placed = true
				break
			}
		}
		if !placed { // orientasi tidak standar: anggap sebagai batas luar
			polys = append(polys, geo.Polygon{h})
		}
	}
	return polys
}

func readDBF(b []byte) ([]map[string]string, error) {
	if len(b) < 32 {
		return nil, errors.New("dbf kosong")
	}
	n := int(binary.LittleEndian.Uint32(b[4:8]))
	hl := int(binary.LittleEndian.Uint16(b[8:10]))
	rl := int(binary.LittleEndian.Uint16(b[10:12]))
	type fd struct {
		name string
		len  int
	}
	var fields []fd
	for o := 32; o+32 <= len(b) && o < hl-1 && b[o] != 0x0D; o += 32 {
		name := strings.TrimRight(string(b[o:o+11]), "\x00 ")
		fields = append(fields, fd{name, int(b[o+16])})
	}
	var out []map[string]string
	for i := 0; i < n; i++ {
		o := hl + i*rl
		if o+rl > len(b) {
			break
		}
		row := map[string]string{}
		p := o + 1
		for _, f := range fields {
			if p+f.len > len(b) {
				break
			}
			row[f.name] = strings.TrimSpace(string(b[p : p+f.len]))
			p += f.len
		}
		out = append(out, row)
	}
	return out, nil
}
