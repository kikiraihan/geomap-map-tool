// Ekspor sisi browser: GeoJSON, KML, CSV koordinat, dan helper unduh file.

export function toFeatureCollection(features) {
  return {
    type: 'FeatureCollection',
    features: features.map((f, i) => ({
      type: 'Feature',
      id: i + 1,
      properties: { name: f.name || '', description: f.description || '' },
      geometry: f.geometry,
    })),
  }
}

const esc = (s) =>
  String(s ?? '').replace(/[<>&'"]/g, (c) => ({ '<': '&lt;', '>': '&gt;', '&': '&amp;', "'": '&apos;', '"': '&quot;' })[c])

function ringKml(r) {
  return r.map(([x, y]) => `${x},${y},0`).join(' ')
}

function polyKml(p) {
  const [outer, ...holes] = p
  return (
    `<Polygon><outerBoundaryIs><LinearRing><coordinates>${ringKml(outer)}</coordinates></LinearRing></outerBoundaryIs>` +
    holes.map((h) => `<innerBoundaryIs><LinearRing><coordinates>${ringKml(h)}</coordinates></LinearRing></innerBoundaryIs>`).join('') +
    `</Polygon>`
  )
}

export function toKML(features, docName = 'Poligon KKPR') {
  const pm = features
    .map((f) => {
      const g = f.geometry
      const body =
        g.type === 'Polygon' ? polyKml(g.coordinates) : `<MultiGeometry>${g.coordinates.map(polyKml).join('')}</MultiGeometry>`
      return `<Placemark><name>${esc(f.name)}</name><description>${esc(f.description)}</description><styleUrl>#poly</styleUrl>${body}</Placemark>`
    })
    .join('\n')
  return `<?xml version="1.0" encoding="UTF-8"?>
<kml xmlns="http://www.opengis.net/kml/2.2"><Document><name>${esc(docName)}</name>
<Style id="poly"><LineStyle><color>ff00a5ff</color><width>2</width></LineStyle><PolyStyle><color>4000a5ff</color></PolyStyle></Style>
${pm}
</Document></kml>`
}

/** CSV titik koordinat ring luar (No;Lintang;Bujur) per poligon. */
export function toCSV(features) {
  const rows = ['Poligon;Titik;Lintang;Bujur']
  features.forEach((f, fi) => {
    const polys = f.geometry.type === 'Polygon' ? [f.geometry.coordinates] : f.geometry.coordinates
    polys.forEach((p) => {
      const r = p[0].slice(0, -1)
      r.forEach(([lng, lat], i) => rows.push(`${f.name || fi + 1};${i + 1};${lat.toFixed(8)};${lng.toFixed(8)}`))
    })
  })
  return rows.join('\n')
}

export function downloadBlob(blob, filename) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

export function downloadText(text, filename, type = 'text/plain') {
  downloadBlob(new Blob([text], { type: `${type};charset=utf-8` }), filename)
}

export function safeName(s) {
  const n = String(s || '')
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9_-]+/g, '_')
    .replace(/^[_-]+|[_-]+$/g, '')
    .slice(0, 50)
  return n || 'polygon_kkpr'
}
