#!/usr/bin/env node
// Makes the desktop app's icon files from desktop/icon-source.svg, drawn by Chromium (Playwright):
//
//   desktop/icons/32x32.png, 128x128.png, 128x128@2x.png (256), icon.png (512)   Linux, and the sources of the rest
//   desktop/icons/icon.icns   macOS: PNG entries from 16 to 1024
//   desktop/icons/icon.ico    Windows: PNG entries 16, 24, 32, 48, 64 and 256
//
//   node scripts/desktop-icons.mjs
//
// The .icns and .ico are written here byte by byte (both are a header and a list of PNGs), so no iconutil, ImageMagick
// or other tool is needed, and the same source gives the same files on any system. oxipng, when installed, makes the
// PNGs smaller. It makes no request outside the machine.
import { spawnSync } from "node:child_process";
import { readFileSync, writeFileSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { chromium } from "playwright";
import { findChromium, repo } from "./harness.mjs";

const svg = readFileSync(join(repo, "desktop/icon-source.svg"), "utf8");
const out = join(repo, "desktop/icons");
const work = mkdtempSync(join(tmpdir(), "scriobh-icons-"));
const exe = findChromium();
const browser = await chromium.launch(exe ? { executablePath: exe } : {});

// One PNG of size x size, with a transparent background around the tile.
async function draw(size) {
  const page = await browser.newPage({ viewport: { width: size, height: size }, deviceScaleFactor: 1 });
  await page.setContent(`<!doctype html><style>html,body{margin:0;background:transparent}svg{display:block;width:${size}px;height:${size}px}</style>${svg}`);
  const file = join(work, `${size}.png`);
  await page.screenshot({ path: file, omitBackground: true });
  await page.close();
  spawnSync("oxipng", ["--opt", "4", "--strip", "all", "--nc", "--quiet", file]); // --nc: keep RGBA; some .ico readers want it
  return readFileSync(file);
}

// The same picture as raw RGBA (not premultiplied), from a canvas, for the .icns's small legacy entries.
async function pixels(size) {
  const page = await browser.newPage();
  const data = await page.evaluate(async ({ svg, size }) => {
    const img = new Image();
    img.src = "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg);
    await img.decode();
    const c = document.createElement("canvas");
    c.width = c.height = size;
    const x = c.getContext("2d");
    x.drawImage(img, 0, 0, size, size);
    return Array.from(x.getImageData(0, 0, size, size).data);
  }, { svg, size });
  await page.close();
  return Uint8Array.from(data);
}

const sizes = [16, 24, 32, 48, 64, 128, 256, 512, 1024];
const png = {};
for (const s of sizes) png[s] = await draw(s);
const raw = { 16: await pixels(16), 32: await pixels(32) };
await browser.close();

writeFileSync(join(out, "32x32.png"), png[32]);
writeFileSync(join(out, "128x128.png"), png[128]);
writeFileSync(join(out, "128x128@2x.png"), png[256]);
writeFileSync(join(out, "icon.png"), png[512]);

// .icns: "icns", the file's length, then one (type, length including its 8-byte head, data) entry per size. The
// retina and large sizes are PNGs. 16 and 32 at 1x are the legacy is32/il32 (red, green and blue planes, each run-length
// coded) with an 8-bit mask (s8mk/l8mk): macOS reads icp4 and icp5 as that legacy form, not as PNG, so they are not used.
const entry = (type, data) => {
  const head = Buffer.alloc(8);
  head.write(type, 0, "ascii");
  head.writeUInt32BE(8 + data.length, 4);
  return Buffer.concat([head, data]);
};
// The icns run-length code, literal runs only (a control byte n-1, then n bytes, n <= 128): valid, and small enough here.
const literal = (bytes) => {
  const parts = [];
  for (let i = 0; i < bytes.length; i += 128) {
    const chunk = bytes.subarray(i, i + 128);
    parts.push(Buffer.from([chunk.length - 1]), Buffer.from(chunk));
  }
  return Buffer.concat(parts);
};
const legacy = (rgba) => {
  const n = rgba.length / 4, plane = (k) => Uint8Array.from({ length: n }, (_, i) => rgba[i * 4 + k]);
  return [Buffer.concat([literal(plane(0)), literal(plane(1)), literal(plane(2))]), Buffer.from(plane(3))];
};
const [rgb16, mask16] = legacy(raw[16]);
const [rgb32, mask32] = legacy(raw[32]);
const entries = [
  entry("is32", rgb16), entry("s8mk", mask16), entry("il32", rgb32), entry("l8mk", mask32),
  ...[["ic07", 128], ["ic08", 256], ["ic09", 512], ["ic10", 1024], ["ic11", 32], ["ic12", 64], ["ic13", 256], ["ic14", 512]].map(([t, s]) => entry(t, png[s])),
];
const icnsHead = Buffer.alloc(8);
icnsHead.write("icns", 0, "ascii");
icnsHead.writeUInt32BE(8 + entries.reduce((n, e) => n + e.length, 0), 4);
writeFileSync(join(out, "icon.icns"), Buffer.concat([icnsHead, ...entries]));

// .ico: a 6-byte header, a 16-byte directory entry per image (0 means 256), then the PNGs.
const icoSizes = [16, 24, 32, 48, 64, 256];
const header = Buffer.alloc(6);
header.writeUInt16LE(0, 0);
header.writeUInt16LE(1, 2);
header.writeUInt16LE(icoSizes.length, 4);
let offset = 6 + 16 * icoSizes.length;
const dir = icoSizes.map((s) => {
  const e = Buffer.alloc(16);
  e.writeUInt8(s === 256 ? 0 : s, 0);
  e.writeUInt8(s === 256 ? 0 : s, 1);
  e.writeUInt8(0, 2); // no palette
  e.writeUInt8(0, 3);
  e.writeUInt16LE(1, 4); // colour planes
  e.writeUInt16LE(32, 6); // bits per pixel
  e.writeUInt32LE(png[s].length, 8);
  e.writeUInt32LE(offset, 12);
  offset += png[s].length;
  return e;
});
writeFileSync(join(out, "icon.ico"), Buffer.concat([header, ...dir, ...icoSizes.map((s) => png[s])]));

rmSync(work, { recursive: true, force: true });
console.log("desktop-icons: wrote 32x32.png, 128x128.png, 128x128@2x.png, icon.png, icon.icns and icon.ico in desktop/icons");
