// Generates the PWA PNG icons (web/public/icons) from the same design as
// web/public/icon.svg: a graphite rounded square with a small bento-grid glyph.
// Only Node built-ins (zlib for PNG encoding). Run: node scripts/make-icons.mjs
import { mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { deflateSync } from 'node:zlib'

const out = join(dirname(fileURLToPath(import.meta.url)), '..', 'public', 'icons')

const hex = (h) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16))
const PAGE = hex('#16171a')
const TILE = hex('#202226')
const LINE = hex('#2c2f35')
const OK = hex('#5cd38e')
const ACC = hex('#7aa7ff')

// Design in a 512 unit square (matches icon.svg): [x, y, w, h, radius, colour].
const shapes = [
  [112, 112, 168, 136, 24, OK],
  [296, 112, 104, 136, 24, ACC],
  [112, 264, 104, 136, 24, ACC],
  [232, 264, 168, 136, 24, LINE],
]

function inRoundRect(px, py, x, y, w, h, r) {
  if (px < x || py < y || px >= x + w || py >= y + h) return false
  const cx = Math.min(Math.max(px, x + r), x + w - r)
  const cy = Math.min(Math.max(py, y + r), y + h - r)
  return (px - cx) ** 2 + (py - cy) ** 2 <= r * r
}

/**
 * Renders the icon at `size` px with 4x4 supersampling. `full` = background
 * fills the whole square (apple-touch-icon: iOS applies its own mask).
 */
function render(size, full) {
  const ss = 4
  const px = new Uint8Array(size * size * 4)
  const k = 512 / size
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      let r = 0,
        g = 0,
        b = 0,
        a = 0
      for (let sy = 0; sy < ss; sy++) {
        for (let sx = 0; sx < ss; sx++) {
          const ux = (x + (sx + 0.5) / ss) * k
          const uy = (y + (sy + 0.5) / ss) * k
          let c = null
          if (full || inRoundRect(ux, uy, 0, 0, 512, 512, 112)) c = TILE
          for (const [sx0, sy0, w, h, rr, col] of shapes) {
            if (inRoundRect(ux, uy, sx0, sy0, w, h, rr)) c = col
          }
          if (c) {
            r += c[0]
            g += c[1]
            b += c[2]
            a += 255
          }
        }
      }
      const n = ss * ss
      const i = (y * size + x) * 4
      // un-premultiply: average colour of covered samples, coverage as alpha
      const cov = a / 255
      px[i] = cov ? Math.round(r / cov) : PAGE[0]
      px[i + 1] = cov ? Math.round(g / cov) : PAGE[1]
      px[i + 2] = cov ? Math.round(b / cov) : PAGE[2]
      px[i + 3] = Math.round(a / n)
    }
  }
  return px
}

const crcTable = Array.from({ length: 256 }, (_, n) => {
  let c = n
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
  return c >>> 0
})
function crc32(buf) {
  let c = 0xffffffff
  for (const byte of buf) c = crcTable[(c ^ byte) & 255] ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}

function chunk(type, data) {
  const len = Buffer.alloc(4)
  len.writeUInt32BE(data.length)
  const td = Buffer.concat([Buffer.from(type, 'ascii'), data])
  const crc = Buffer.alloc(4)
  crc.writeUInt32BE(crc32(td))
  return Buffer.concat([len, td, crc])
}

function png(size, rgba) {
  const ihdr = Buffer.alloc(13)
  ihdr.writeUInt32BE(size, 0)
  ihdr.writeUInt32BE(size, 4)
  ihdr[8] = 8 // bit depth
  ihdr[9] = 6 // RGBA
  const raw = Buffer.alloc(size * (size * 4 + 1))
  for (let y = 0; y < size; y++) {
    raw[y * (size * 4 + 1)] = 0 // filter: none
    Buffer.from(rgba.buffer, y * size * 4, size * 4).copy(raw, y * (size * 4 + 1) + 1)
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', ihdr),
    chunk('IDAT', deflateSync(raw, { level: 9 })),
    chunk('IEND', Buffer.alloc(0)),
  ])
}

mkdirSync(out, { recursive: true })
for (const [name, size, full] of [
  ['icon-192.png', 192, false],
  ['icon-512.png', 512, false],
  ['apple-touch-icon.png', 180, true],
]) {
  writeFileSync(join(out, name), png(size, render(size, full)))
  console.log(`wrote icons/${name} (${size}x${size})`)
}
