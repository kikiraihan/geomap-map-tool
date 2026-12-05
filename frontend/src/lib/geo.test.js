import { test } from 'node:test'
import assert from 'node:assert/strict'
import { areaM2, ringArea, outerRingLatLng, replaceOuterRing, vertexCount } from './geo.js'

test('luas elipsoid sama dengan pyproj & backend Go', () => {
  const sq = [[106.827, -6.175], [106.8279, -6.175], [106.8279, -6.1759], [106.827, -6.1759], [106.827, -6.175]]
  assert.ok(Math.abs(ringArea(sq) - 9914.0279) < 0.05)
  const big = [[116.0, 0.5], [116.01, 0.5], [116.01, 0.49], [116.0, 0.49], [116.0, 0.5]]
  assert.ok(Math.abs(ringArea(big) - 1230862.503) / 1230862.503 < 1e-6)
  const holed = { type: 'Polygon', coordinates: [sq, [[106.8273, -6.1753], [106.8276, -6.1753], [106.8276, -6.1756], [106.8273, -6.1756], [106.8273, -6.1753]]] }
  assert.ok(areaM2(holed) < 9914 && areaM2(holed) > 8700)
})

test('ring luar <-> lat/lng', () => {
  const g = replaceOuterRing(null, [[-6.1, 106.1], [-6.1, 106.2], [-6.2, 106.2]])
  assert.equal(g.coordinates[0].length, 4)
  assert.deepEqual(outerRingLatLng(g), [[-6.1, 106.1], [-6.1, 106.2], [-6.2, 106.2]])
  assert.equal(vertexCount(g), 3)
})
