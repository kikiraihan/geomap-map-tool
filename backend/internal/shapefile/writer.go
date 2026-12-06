// Package shapefile menulis dan membaca ESRI Shapefile bertipe Polygon
// (.shp, .shx, .dbf, .prj, .cpg) tanpa dependency eksternal.
package shapefile

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kikiraihan/geomap-map-tool/backend/internal/geo"
)

const (
	fileCode     = 9994
	version      = 1000
	shapePolygon = 5
	headerBytes  = 100
)

// CRS yang didukung untuk output.
const (
	CRS3857 = "3857" // WGS 1984 Web Mercator Auxiliary Sphere (standar unggah OSS RBA)
	CRS4326 = "4326" // WGS 1984 geografis (derajat)
)

// Field definisi kolom DBF.
type Field struct {
	Name    string
	Type    byte // 'C' karakter, 'N' numerik
	Length  int
	Decimal int
}

// DefaultFields atribut yang ditulis ke DBF.
var DefaultFields = []Field{
	{Name: "ID", Type: 'N', Length: 10},
	{Name: "NAMA", Type: 'C', Length: 100},
	{Name: "KET", Type: 'C', Length: 254},
	{Name: "LUAS_M2", Type: 'N', Length: 19, Decimal: 2},
	{Name: "LUAS_HA", Type: 'N', Length: 19, Decimal: 4},
}

// Files hasil penulisan shapefile.
type Files struct {
	SHP, SHX, DBF, PRJ, CPG []byte
}

// Write membuat shapefile dari feature lon/lat (WGS 84). Geometri dinormalisasi
// (ring tertutup, luar CW, lubang CCW) lalu diproyeksikan sesuai crs.
func Write(features []geo.Feature, crs string) (*Files, error) {
	if len(features) == 0 {
		return nil, errors.New("tidak ada feature untuk ditulis")
	}
	var prj string
	var project func(geo.Point) geo.Point
	switch crs {
	case "", CRS3857:
		prj, project = geo.PRJ3857, geo.ToMercator
	case CRS4326:
		prj, project = geo.PRJ4326, func(p geo.Point) geo.Point { return p }
	default:
		return nil, fmt.Errorf("CRS %q tidak didukung (gunakan 3857 atau 4326)", crs)
	}

	type rec struct {
		f      geo.Feature // terproyeksi
		areaM2 float64
	}
	recs := make([]rec, 0, len(features))
	total := geo.EmptyBBox()
	for i, f := range features {
		n := geo.Normalize(f)
		if len(n.Polygons) == 0 {
			return nil, fmt.Errorf("fitur #%d tidak memiliki poligon yang valid", i+1)
		}
		area := geo.FeatureGeodesicArea(n)
		p := geo.TransformFeature(n, project)
		total = total.Union(p.Bounds())
		recs = append(recs, rec{f: p, areaM2: area})
	}

	// --- SHP & SHX ---
	var shpBody, shxBody bytes.Buffer
	offset := headerBytes / 2 // dalam word 16-bit
	for i, r := range recs {
		content := polygonContent(r.f)
		contentWords := len(content) / 2
		writeBE(&shpBody, int32(i+1))
		writeBE(&shpBody, int32(contentWords))
		shpBody.Write(content)

		writeBE(&shxBody, int32(offset))
		writeBE(&shxBody, int32(contentWords))
		offset += 4 + contentWords
	}
	shp := append(header(total, headerBytes+shpBody.Len()), shpBody.Bytes()...)
	shx := append(header(total, headerBytes+shxBody.Len()), shxBody.Bytes()...)

	// --- DBF ---
	rows := make([][]string, len(recs))
	for i, r := range recs {
		src := features[i]
		rows[i] = []string{
			fmt.Sprintf("%d", i+1),
			src.Name,
			src.Description,
			fmt.Sprintf("%.2f", r.areaM2),
			fmt.Sprintf("%.4f", r.areaM2/10000),
		}
	}
	dbf, err := writeDBF(DefaultFields, rows)
	if err != nil {
		return nil, err
	}

	return &Files{SHP: shp, SHX: shx, DBF: dbf, PRJ: []byte(prj), CPG: []byte("UTF-8")}, nil
}

// Zip membungkus shapefile ke dalam zip; semua file berada di root zip
// (tanpa folder) agar langsung bisa diunggah ke OSS RBA.
func Zip(w io.Writer, base string, f *Files) error {
	zw := zip.NewWriter(w)
	now := time.Now()
	entries := []struct {
		ext  string
		data []byte
	}{{".shp", f.SHP}, {".shx", f.SHX}, {".dbf", f.DBF}, {".prj", f.PRJ}, {".cpg", f.CPG}}
	for _, e := range entries {
		h := &zip.FileHeader{Name: base + e.ext, Method: zip.Deflate, Modified: now}
		fw, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := fw.Write(e.data); err != nil {
			return err
		}
	}
	return zw.Close()
}

func writeBE(b *bytes.Buffer, v int32) { _ = binary.Write(b, binary.BigEndian, v) }
func writeLE(b *bytes.Buffer, v any)   { _ = binary.Write(b, binary.LittleEndian, v) }

func header(b geo.BBox, totalBytes int) []byte {
	var h bytes.Buffer
	writeBE(&h, fileCode)
	for i := 0; i < 5; i++ {
		writeBE(&h, 0)
	}
	writeBE(&h, int32(totalBytes/2))
	writeLE(&h, int32(version))
	writeLE(&h, int32(shapePolygon))
	writeLE(&h, [8]float64{b[0], b[1], b[2], b[3], 0, 0, 0, 0})
	return h.Bytes()
}

func polygonContent(f geo.Feature) []byte {
	var parts []int32
	var pts []geo.Point
	for _, p := range f.Polygons {
		for _, r := range p {
			parts = append(parts, int32(len(pts)))
			pts = append(pts, r...)
		}
	}
	b := f.Bounds()
	var c bytes.Buffer
	writeLE(&c, int32(shapePolygon))
	writeLE(&c, [4]float64{b[0], b[1], b[2], b[3]})
	writeLE(&c, int32(len(parts)))
	writeLE(&c, int32(len(pts)))
	writeLE(&c, parts)
	for _, p := range pts {
		writeLE(&c, [2]float64{p[0], p[1]})
	}
	return c.Bytes()
}

func writeDBF(fields []Field, rows [][]string) ([]byte, error) {
	var b bytes.Buffer
	now := time.Now()
	recLen := 1
	for _, f := range fields {
		recLen += f.Length
	}
	hdrLen := 32 + 32*len(fields) + 1
	b.WriteByte(0x03)
	b.Write([]byte{byte(now.Year() - 1900), byte(now.Month()), byte(now.Day())})
	writeLE(&b, uint32(len(rows)))
	writeLE(&b, uint16(hdrLen))
	writeLE(&b, uint16(recLen))
	b.Write(make([]byte, 20))
	for _, f := range fields {
		if len(f.Name) > 10 {
			return nil, fmt.Errorf("nama field %q > 10 karakter", f.Name)
		}
		name := make([]byte, 11)
		copy(name, f.Name)
		b.Write(name)
		b.WriteByte(f.Type)
		b.Write(make([]byte, 4))
		b.WriteByte(byte(f.Length))
		b.WriteByte(byte(f.Decimal))
		b.Write(make([]byte, 14))
	}
	b.WriteByte(0x0D)
	for _, row := range rows {
		b.WriteByte(' ')
		for i, f := range fields {
			v := ""
			if i < len(row) {
				v = row[i]
			}
			b.WriteString(formatField(f, v))
		}
	}
	b.WriteByte(0x1A)
	return b.Bytes(), nil
}

func formatField(f Field, v string) string {
	v = strings.ReplaceAll(strings.ReplaceAll(v, "\r", " "), "\n", " ")
	if f.Type == 'N' {
		if len(v) > f.Length {
			v = v[:f.Length]
		}
		return strings.Repeat(" ", f.Length-len(v)) + v
	}
	v = truncateUTF8(v, f.Length)
	return v + strings.Repeat(" ", f.Length-len(v))
}

// truncateUTF8 memotong string ke maksimal n byte tanpa memotong karakter multibyte.
func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
