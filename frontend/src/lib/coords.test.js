import { test } from 'node:test'
import assert from 'node:assert/strict'
import { parseCoordValue, parseCoordinateText, toDMS, utmToLatLng, parseUtmText } from './coords.js'

const near = (a, b, tol = 1e-6) => assert.ok(Math.abs(a - b) < tol, `${a} != ${b}`)

test('nilai desimal & DMS', () => {
  near(parseCoordValue('-6.175').value, -6.175)
  near(parseCoordValue('-6,175').value, -6.175)
  near(parseCoordValue(`6°10'30"S`).value, -6.175)
  near(parseCoordValue(`6° 10' 30" LS`).value, -6.175)
  near(parseCoordValue('106 49 38.4 BT').value, 106.8273333)
  assert.equal(parseCoordValue(`106°49'38"E`).hemi, 'lng')
  assert.equal(parseCoordValue('abc'), null)
})

test('teks multi-baris berbagai format', () => {
  const txt = `Lintang;Bujur
-6.1750;106.8270
-6.1750, 106.8279
1. -6.1759 106.8279
-6,1759\t106,8270
6°10'30"S 106°49'37.2"E`
  const { points, errors } = parseCoordinateText(txt)
  assert.equal(errors.length, 0, JSON.stringify(errors))
  assert.equal(points.length, 5)
  near(points[0][0], -6.175)
  near(points[3][1], 106.827)
  near(points[4][1], 106.827)
})

test('urutan bujur-lintang & auto-tukar', () => {
  const r = parseCoordinateText('106.827, -6.175', 'lnglat')
  assert.deepEqual(r.points[0], [-6.175, 106.827])
  const s = parseCoordinateText('106.827, -6.175')
  assert.deepEqual(s.points[0], [-6.175, 106.827])
})

test('error baris salah', () => {
  const r = parseCoordinateText('-6.1, 106.8\n-6.2 xx\n')
  assert.equal(r.points.length, 1)
  assert.equal(r.errors.length, 1)
})

test('toDMS', () => {
  assert.equal(toDMS(-6.175, true), `6°10'30.00" LS`)
  assert.equal(toDMS(106.8272, false), `106°49'37.92" BT`)
})

test('UTM zona 48S (dibandingkan dengan pyproj)', () => {
  const [lat, lng] = utmToLatLng(702183.3220509773, 9317059.38302807, 48, true)
  near(lat, -6.1754, 1e-7)
  near(lng, 106.8272, 1e-7)
  const r = parseUtmText('702183.32 9317059.38\n9317059.38, 702183.32', 48, true)
  assert.equal(r.points.length, 2)
  near(r.points[1][1], 106.8272, 1e-6)
})
