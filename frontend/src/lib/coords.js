// Utilitas koordinat: parsing desimal / DMS / UTM, format DMS, deteksi lat-lng tertukar.

/** Format derajat desimal ke DMS, mis. 6°10'31.20" LS */
export function toDMS(value, isLat) {
  const hemi = isLat ? (value < 0 ? 'LS' : 'LU') : value < 0 ? 'BB' : 'BT'
  const abs = Math.abs(value)
  let d = Math.floor(abs)
  let m = Math.floor((abs - d) * 60)
  let s = (abs - d - m / 60) * 3600
  if (s >= 59.995) {
    s = 0
    m += 1
  }
  if (m >= 60) {
    m = 0
    d += 1
  }
  return `${d}°${String(m).padStart(2, '0')}'${s.toFixed(2).padStart(5, '0')}" ${hemi}`
}

const HEMI_NEG = /^(S|LS|W|BB)$/i
const HEMI_ANY = /(LS|LU|BT|BB|N|S|E|W)$/i

/**
 * Parsing satu nilai koordinat: desimal ("-6.175", "-6,175"), atau DMS
 * ("6°10'30.5\"S", "6 10 30.5 LS", "106°49'38\" BT").
 * Mengembalikan { value, hemi } atau null. hemi: 'lat' | 'lng' | null.
 */
export function parseCoordValue(raw) {
  if (raw == null) return null
  let s = String(raw).trim().replace(/[′’]/g, "'").replace(/[″”]/g, '"').replace(/º/g, '°')
  if (!s) return null
  let hemi = null
  let neg = false
  const hm = s.match(HEMI_ANY)
  if (hm) {
    const h = hm[1].toUpperCase()
    hemi = ['N', 'S', 'LU', 'LS'].includes(h) ? 'lat' : 'lng'
    neg = HEMI_NEG.test(h)
    s = s.slice(0, s.length - hm[1].length).trim()
  }
  const lead = s.match(/^[NSEW]/i)
  if (lead && !hemi) {
    const h = lead[0].toUpperCase()
    hemi = h === 'N' || h === 'S' ? 'lat' : 'lng'
    neg = h === 'S' || h === 'W'
    s = s.slice(1).trim()
  }
  // DMS bila ada simbol derajat/menit atau 2-3 bagian angka dipisah spasi
  const isDms = /[°'"d]/.test(s) || /^-?\d+(\.\d+)?\s+\d+(\.\d+)?(\s+\d+(\.\d+)?)?$/.test(s)
  let value
  if (isDms) {
    const parts = s.split(/[°'"d\s:]+/).filter(Boolean).map((p) => Number(p.replace(',', '.')))
    if (!parts.length || parts.some((n) => Number.isNaN(n))) return null
    const [d, m = 0, sec = 0] = parts
    if (m >= 60 || sec >= 60) return null
    value = Math.abs(d) + m / 60 + sec / 3600
    if (d < 0 || Object.is(d, -0) || s.startsWith('-')) neg = true
  } else {
    const n = Number(s.replace(',', '.'))
    if (Number.isNaN(n)) return null
    value = n
  }
  if (neg) value = -Math.abs(value)
  return { value, hemi }
}

/** Pisahkan satu baris menjadi dua token koordinat. */
function splitLine(line) {
  let l = line.trim()
  if (!l) return null
  // tab / titik koma / pipa (paste dari Excel)
  for (const sep of ['\t', ';', '|']) {
    if (l.includes(sep)) {
      const p = l.split(sep).map((x) => x.trim()).filter(Boolean)
      if (p.length >= 2) return p
    }
  }
  // koma sebagai pemisah antar nilai: "-6.175, 106.827" atau "-6.175,106.827"
  const dotNums = l.match(/^\s*(-?[\d.]+)\s*,\s*(-?[\d.]+)\s*(,.*)?$/)
  if (dotNums) return [dotNums[1], dotNums[2]]
  // nilai berhuruf belahan bumi: "6°10'30\"S 106°49'38\"E"
  const hemiSplit = l.match(/^(.+?(?:LS|LU|BT|BB|N|S|E|W))[\s,]+(.+)$/i)
  if (hemiSplit) return [hemiSplit[1], hemiSplit[2]]
  // "-6,175 106,827" (koma desimal) atau "-6.175 106.827"
  const p = l.split(/\s+/)
  if (p.length === 2) return p
  if (p.length === 4 && p.every((x) => /^-?[\d.,]+$/.test(x))) return null
  if (l.includes(',')) {
    const c = l.split(',').map((x) => x.trim())
    if (c.length >= 2) return c
  }
  return null
}

/**
 * Parsing teks multi-baris menjadi array [lat, lng].
 * order: 'latlng' (Lintang, Bujur — default) | 'lnglat'.
 * Baris judul / tidak valid dilaporkan di errors. Lat/lng tertukar dideteksi otomatis.
 */
export function parseCoordinateText(text, order = 'latlng') {
  const points = []
  const errors = []
  const lines = String(text || '').split(/\r?\n/)
  lines.forEach((line, i) => {
    if (!line.trim()) return
    // buang nomor urut di depan: "1. -6.1, 106.8" / "1\t-6.1\t106.8"
    let l = line.replace(/^\s*(titik|pt|p)?\s*\d+\s*[.)]\s+/i, '')
    let parts = splitLine(l)
    if (parts && parts.length >= 3 && /^\d+$/.test(parts[0].trim())) parts = parts.slice(1)
    if (!parts || parts.length < 2) {
      if (!/^[a-z\s,;\t|_]+$/i.test(line.trim())) errors.push({ line: i + 1, text: line, msg: 'Format tidak dikenali' })
      return
    }
    const a = parseCoordValue(parts[0])
    const b = parseCoordValue(parts[1])
    if (!a || !b) {
      // baris judul (mis. "Lintang;Bujur") diabaikan tanpa error
      if (!/\d/.test(line)) return
      errors.push({ line: i + 1, text: line, msg: 'Nilai koordinat tidak valid' })
      return
    }
    let lat, lng
    if (a.hemi === 'lng' || b.hemi === 'lat') {
      lat = b.value
      lng = a.value
    } else if (a.hemi === 'lat' || b.hemi === 'lng') {
      lat = a.value
      lng = b.value
    } else if (order === 'lnglat') {
      lat = b.value
      lng = a.value
    } else {
      lat = a.value
      lng = b.value
    }
    // auto-tukar bila jelas tertukar (lintang > 90)
    if (Math.abs(lat) > 90 && Math.abs(lng) <= 90) [lat, lng] = [lng, lat]
    if (Math.abs(lat) > 90 || Math.abs(lng) > 180) {
      errors.push({ line: i + 1, text: line, msg: 'Di luar rentang (lintang ±90, bujur ±180)' })
      return
    }
    points.push([lat, lng])
  })
  return { points, errors }
}

/** Parsing satu input "ke koordinat" (lat, lng) dari kotak pencarian. */
export function parseSinglePoint(text) {
  const { points } = parseCoordinateText(text)
  return points.length === 1 ? points[0] : null
}

// ---------------- UTM (WGS 84) ----------------
const a = 6378137
const f = 1 / 298.257223563
const k0 = 0.9996
const e2 = f * (2 - f)
const ep2 = e2 / (1 - e2)

/** Konversi UTM ke [lat, lng]. zone 46–54 untuk Indonesia; south=true untuk belahan selatan. */
export function utmToLatLng(easting, northing, zone, south) {
  const x = easting - 500000
  const y = south ? northing - 10000000 : northing
  const m = y / k0
  const mu = m / (a * (1 - e2 / 4 - (3 * e2 * e2) / 64 - (5 * e2 ** 3) / 256))
  const e1 = (1 - Math.sqrt(1 - e2)) / (1 + Math.sqrt(1 - e2))
  const phi1 =
    mu +
    ((3 * e1) / 2 - (27 * e1 ** 3) / 32) * Math.sin(2 * mu) +
    ((21 * e1 * e1) / 16 - (55 * e1 ** 4) / 32) * Math.sin(4 * mu) +
    ((151 * e1 ** 3) / 96) * Math.sin(6 * mu) +
    ((1097 * e1 ** 4) / 512) * Math.sin(8 * mu)
  const n1 = a / Math.sqrt(1 - e2 * Math.sin(phi1) ** 2)
  const t1 = Math.tan(phi1) ** 2
  const c1 = ep2 * Math.cos(phi1) ** 2
  const r1 = (a * (1 - e2)) / (1 - e2 * Math.sin(phi1) ** 2) ** 1.5
  const d = x / (n1 * k0)
  const lat =
    phi1 -
    ((n1 * Math.tan(phi1)) / r1) *
      ((d * d) / 2 -
        ((5 + 3 * t1 + 10 * c1 - 4 * c1 * c1 - 9 * ep2) * d ** 4) / 24 +
        ((61 + 90 * t1 + 298 * c1 + 45 * t1 * t1 - 252 * ep2 - 3 * c1 * c1) * d ** 6) / 720)
  const lng0 = ((zone - 1) * 6 - 180 + 3) * (Math.PI / 180)
  const lng =
    lng0 +
    (d - ((1 + 2 * t1 + c1) * d ** 3) / 6 + ((5 - 2 * c1 + 28 * t1 - 3 * c1 * c1 + 8 * ep2 + 24 * t1 * t1) * d ** 5) / 120) /
      Math.cos(phi1)
  return [(lat * 180) / Math.PI, (lng * 180) / Math.PI]
}

/** Parsing teks UTM "easting northing" per baris. */
export function parseUtmText(text, zone, south) {
  const points = []
  const errors = []
  String(text || '')
    .split(/\r?\n/)
    .forEach((line, i) => {
      if (!line.trim()) return
      const nums = line
        .replace(/^\s*\d+\s*[.)]\s+/, '')
        .split(/[\s,;\t|]+/)
        .map((s) => Number(s))
        .filter((n) => !Number.isNaN(n))
      const big = nums.filter((n) => Math.abs(n) >= 100000)
      if (big.length < 2) {
        if (/\d/.test(line)) errors.push({ line: i + 1, text: line, msg: 'Butuh Easting (X) dan Northing (Y)' })
        return
      }
      let [e, n] = big
      if (e > 1000000 && n < 1000000) [e, n] = [n, e]
      points.push(utmToLatLng(e, n, zone, south))
    })
  return { points, errors }
}
