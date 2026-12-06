import { test } from 'node:test'
import assert from 'node:assert/strict'
import { tilesFor } from './reference.js'

test('tilesFor menutupi bounds dengan petak sejajar grid', () => {
  const t = tilesFor([106.8215, -6.1795, 106.8335, -6.1705], 0.01)
  assert.equal(t.length, 2) // x: 106.82–106.83 & 106.83–106.84, y: -6.18–-6.17
  assert.deepEqual(t[0].bbox, [106.82, -6.18, 106.83, -6.17])
  assert.equal(tilesFor([100, -7, 110, -6], 0.01), null) // terlalu luas
})
