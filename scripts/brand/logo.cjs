// tyr mark ("Load t") generator: writes the SVG masters and the terminal
// banners in docs/images/brand/ (rules: docs/brand.md).
//
// Needs two pinned packages, installed outside the repository:
//   npm install --no-save --prefix /tmp/brandtools opentype.js@1.3.4 @fontsource/ibm-plex-sans@5.1.0
//   (cd /tmp/brandtools && node /path/to/tyr/scripts/brand/logo.cjs /path/to/tyr/docs/images/brand)
// It reads IBM Plex Sans SemiBold and Medium (SIL OFL 1.1) from @fontsource and
// outlines the type; the masters contain no live text. scripts/brand/render.sh
// renders the PNG files from the masters.
//
// The mark: IBM Plex Sans SemiBold's lowercase t whose ascender is replaced by
// a point resting on the stem, a weight on a column that holds. The point is
// the dateo family trait (dateo, molekai, marathon, YakHack each draw it their
// own way); here it is the load tyr puts on a part.
const fs = require('fs');
const path = require('path');
// Packages come from the working directory (see the install line above).
const opentype = require('module').createRequire(path.join(process.cwd(), 'index.js'))('opentype.js');

const OUT = process.argv[2] || 'out';
fs.mkdirSync(OUT, { recursive: true });
const FONTS = path.join(process.cwd(), 'node_modules/@fontsource/ibm-plex-sans/files/');
const semibold = opentype.loadSync(FONTS + 'ibm-plex-sans-latin-600-normal.woff');
const medium = opentype.loadSync(FONTS + 'ibm-plex-sans-latin-500-normal.woff');

const r2 = (v) => Math.round(v * 100) / 100;

// ---------------------------------------------------------------- the t
// Font units, y up, from Plex SemiBold's t (advance 374): stem x 102-230 (128),
// crossbar y 420-522 (the x-height) from x 25 to 337, hook ending in a flat
// terminal at x 329, 102 high. The ascender above the crossbar is dropped; the
// point (diameter dot) sits gap above the crossbar, centred on the stem.
// The small cut widens the stem and the crossbar, opens the gap and enlarges
// the point so the parts stay apart at 16 px.
const CUTS = {
  regular: { stem: 128, bar: 102, dot: 140, gap: 46, left: 77, right: 107, hook: 99 },
  small: { stem: 156, bar: 124, dot: 176, gap: 68, left: 112, right: 150, hook: 136 },
};
function loadT(cut) {
  const c = CUTS[cut];
  const x0 = 102, x1 = x0 + c.stem;
  const L = x0 - c.left, R = x1 + c.right, T = x1 + c.hook; // crossbar ends, hook terminal
  const top = 522, bot = top - c.bar;
  // outline (clockwise in y-up = counter-clockwise on screen, like the glyph)
  const pts = [
    ['M', T, 0], ['L', 237 + (c.stem - 128), 0],
    ['Q', 171, 0, 137, 35], ['Q', x0, 69, x0, 133],
    ['L', x0, bot], ['L', L, bot], ['L', L, top], ['L', R, top], ['L', R, bot],
    ['L', x1, bot], ['L', x1, c.bar], ['L', T, c.bar], ['Z'],
  ];
  const cx = (x0 + x1) / 2;
  const cy = top + c.gap + c.dot / 2;
  return { pts, dot: { cx, cy, r: c.dot / 2 }, left: L, right: Math.max(R, T), top: cy + c.dot / 2, adv: 374 + (c.stem - 128) };
}
// Place the t: scale k, x of the font origin ox, baseline yb (y down).
function tPath(t, k, ox, yb) {
  const P = (x, y) => `${r2(ox + x * k)} ${r2(yb - y * k)}`;
  const d = t.pts.map((p) => {
    if (p[0] === 'Z') return 'Z';
    if (p[0] === 'Q') return `Q${P(p[1], p[2])} ${P(p[3], p[4])}`;
    return `${p[0]}${P(p[1], p[2])}`;
  }).join(' ');
  const cx = ox + t.dot.cx * k, cy = yb - t.dot.cy * k, r = t.dot.r * k;
  // same winding as the t, so a union under nonzero
  const dot = `M${r2(cx - r)} ${r2(cy)} A${r2(r)} ${r2(r)} 0 1 0 ${r2(cx + r)} ${r2(cy)} A${r2(r)} ${r2(r)} 0 1 0 ${r2(cx - r)} ${r2(cy)} Z`;
  return d + ' ' + dot;
}

function svg({ w, h, title, body }) {
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${w} ${h}" width="${w}" height="${h}" role="img" aria-labelledby="title">\n  <title id="title">${title}</title>\n${body}\n</svg>\n`;
}
function textPath(font, text, x, y, size) {
  const p = font.getPath(text, x, y, size, { kerning: true });
  return { d: p.toPathData(2), adv: font.getAdvanceWidth(text, size, { kerning: true }) };
}

// ---------------------------------------------------------------- colours
// dateo Design System tokens (light / dark)
const C = {
  brand: '#1f5fd1', fg: '#121823', fgMuted: '#465163',
  brandDark: '#5c95f2', fgDark: '#e8ecf2', fgMutedDark: '#b3bdcb',
  white: '#ffffff', black: '#121823',
};
const variants = {
  light: { t: C.brand, text: C.fg, by: C.fgMuted },
  dark: { t: C.brandDark, text: C.fgDark, by: C.fgMutedDark },
  white: { t: C.white, text: C.white, by: 'rgba(255,255,255,0.75)' },
  black: { t: C.black, text: C.black, by: C.black },
};
const fillOf = (col) => (col.startsWith('rgba') ? 'fill="#ffffff" fill-opacity="0.75"' : `fill="${col}"`);

// ---------------------------------------------------------------- symbol
// 256 canvas; the t (with its point) 200 units high, centred, 2 units above
// the optical centre.
function symbol(cut) {
  const t = loadT(cut);
  const H = t.top; // baseline to the top of the point
  const k = (cut === 'small' ? 212 : 200) / H;
  const w = (t.right - t.left) * k;
  const ox = (256 - w) / 2 - t.left * k;
  const yb = 128 + (H * k) / 2 - 2;
  return tPath(t, k, ox, yb);
}
for (const cut of ['regular', 'small']) {
  const d = symbol(cut);
  for (const [name, col] of Object.entries(variants)) {
    const file = `tyr-symbol${cut === 'small' ? '-small' : ''}-${name}.svg`;
    fs.writeFileSync(path.join(OUT, file), svg({ w: 256, h: 256, title: 'tyr', body: `  <path fill="${col.t}" d="${d}"/>` }));
  }
}
// App icon and favicon tile: the small cut in white on brand, 22 % corner radius.
{
  const d = symbol('small');
  const k = 0.7;
  const o = (256 - 256 * k) / 2;
  fs.writeFileSync(path.join(OUT, 'tyr-app-icon.svg'), svg({ w: 256, h: 256, title: 'tyr',
    body: `  <rect width="256" height="256" rx="56" fill="${C.brand}"/>\n  <path fill="${C.white}" transform="translate(${o} ${o}) scale(${k})" d="${d}"/>` }));
}

// ---------------------------------------------------------------- wordmark
// "tyr": the load t replaces the first letter, "yr" is Plex SemiBold. Font
// size so the x-height is 100 units (Plex SemiBold: 522 units).
const SIZE = (1000 * 100) / 522;
const k = SIZE / 1000;
const PAD = 8;
function wordmark(withBy) {
  const t = loadT('regular');
  const ox = PAD - t.left * k;
  const yb = PAD + t.top * k; // the point is the highest part
  const tD = tPath(t, k, ox, yb);
  const kern = semibold.getKerningValue(semibold.charToGlyph('t'), semibold.charToGlyph('y')) * k;
  const x = ox + t.adv * k + kern;
  const rest = textPath(semibold, 'yr', x, yb, SIZE);
  const rEdge = x + rest.adv - (393 - 373) * k; // ink edge of the r
  const desc = 200 * k; // the y's descender
  let w = Math.ceil(rEdge + PAD);
  let h = Math.ceil(yb + desc + PAD);
  let by = '';
  if (withBy) {
    // "by dateo", Plex Medium, right-aligned to the r, its cap line half a
    // stem below the descender. The family rule is 30 % of the wordmark's
    // size; "tyr" is too short for that, so it spans the width of "yr".
    const bsize = Math.min(SIZE * 0.3 * 1.25, (rEdge - x) / medium.getAdvanceWidth('by dateo', 1));
    const adv = medium.getAdvanceWidth('by dateo', bsize);
    const byY = yb + desc + 128 * k * 0.5 + bsize * 0.72;
    by = textPath(medium, 'by dateo', rEdge - adv, byY, bsize).d;
    h = Math.ceil(byY + bsize * 0.22 + PAD);
  }
  return { t: tD, rest: rest.d, by, w, h };
}
for (const withBy of [false, true]) {
  const wm = wordmark(withBy);
  for (const [name, col] of Object.entries(variants)) {
    const file = `tyr-wordmark${withBy ? '-by-dateo' : ''}-${name}.svg`;
    let body = `  <g id="symbol"><path fill="${col.t}" d="${wm.t}"/></g>\n  <g id="wordmark"><path fill="${col.text}" d="${wm.rest}"/></g>`;
    if (withBy) body += `\n  <g id="endorsement"><path ${fillOf(col.by)} d="${wm.by}"/></g>`;
    fs.writeFileSync(path.join(OUT, file), svg({ w: wm.w, h: wm.h, title: withBy ? 'tyr by dateo' : 'tyr', body }));
  }
}

// ---------------------------------------------------------------- social preview
// 1280 x 640 for GitHub's social preview, on nav-bg: the endorsed wordmark in
// its dark colours and the pitch, all outlined, in the left half; render.sh
// places the TUI's overview screen in the right half. Keep 80 px clear at every edge
// (GitHub crops the sides on some cards).
{
  const navBg = '#0f1724';
  const wm = wordmark(true);
  const sc = 150 / wm.h;
  const x0 = 80, y0 = 120;
  const col = variants.dark;
  const lines = [
    [semibold, 'Know your hardware.', 40, C.fgDark],
    [semibold, 'Then put it to the test.', 40, C.fgDark],
    [medium, 'Inventory, health checks and stress tests', 21, C.fgMutedDark],
    [medium, 'for Linux servers. One static binary.', 21, C.fgMutedDark],
  ];
  let y = y0 + wm.h * sc;
  const text = lines.map(([font, str, size, fill], i) => {
    y += i === 0 ? 78 : i === 2 ? 50 : size * 1.3;
    return `  <path fill="${fill}" d="${textPath(font, str, x0, y, size).d}"/>`;
  }).join('\n');
  const body = `  <rect width="1280" height="640" fill="${navBg}"/>\n` +
    `  <g transform="translate(${x0 - PAD * sc} ${y0}) scale(${r2(sc)})">\n` +
    `    <path fill="${col.t}" d="${wm.t}"/>\n    <path fill="${col.text}" d="${wm.rest}"/>\n    <path fill="${col.by}" d="${wm.by}"/>\n  </g>\n` + text;
  fs.writeFileSync(path.join(OUT, 'tyr-social-preview.svg'), svg({ w: 1280, h: 640, title: 'tyr by dateo: know your hardware, then put it to the test', body }));
}

// ---------------------------------------------------------------- terminal
// The same mark on a pixel grid, drawn with Unicode half blocks (one cell =
// two square pixels); "#" is ink. The banners hold no colour codes: a program
// that prints them colours the t's columns in brand (#5C95F2 on dark
// terminals, #1F5FD1 on light ones) and "by dateo" dim.
function halfBlocks(rows) {
  const w = Math.max(...rows.map((r) => r.length));
  const g = rows.map((r) => r.padEnd(w, '.'));
  if (g.length % 2) g.push('.'.repeat(w));
  const out = [];
  for (let y = 0; y < g.length; y += 2) {
    let line = '';
    for (let x = 0; x < w; x++) {
      const a = g[y][x] === '#', b = g[y + 1][x] === '#';
      line += a && b ? '█' : a ? '▀' : b ? '▄' : ' ';
    }
    out.push(line.replace(/\s+$/, ''));
  }
  return out;
}
function sevenBit(rows) {
  return halfBlocks(rows).map((l) => l.replace(/█/g, '#').replace(/▀/g, '"').replace(/▄/g, '.'));
}
// Start banner: x-height 11 pixels, the point 3 x 2 (one cell), gap 1, stem 3.
const T = [
  '..###...', '..###...', '........',
  '########', '########',
  '..###...', '..###...', '..###...', '..###...', '..###...', '..###...', '..###...',
  '..######', '...#####',
];
const Y = [
  '', '', '',
  '###.....###', '###.....###', '.###...###.', '.###...###.', '..###.###..', '..###.###..',
  '...#####...', '...#####...', '....###....', '....###....', '....###....',
  '...###.....', '..###......', '####.......', '###........',
];
const R = [
  '', '', '',
  '###..###', '###.####', '#####...', '####....', '###.....', '###.....',
  '###.....', '###.....', '###.....', '###.....', '###.....',
];
function compose(parts, gap) {
  const h = Math.max(...parts.map((p) => p.length));
  const rows = [];
  for (let y = 0; y < h; y++) {
    rows.push(parts.map((p) => {
      const w = Math.max(...p.filter(Boolean).map((r) => r.length));
      return (p[y] || '').padEnd(w, '.');
    }).join('.'.repeat(gap)));
  }
  return rows;
}
{
  const rows = compose([T, Y, R], 2);
  const art = halfBlocks(rows);
  const width = Math.max(...art.map((l) => l.length));
  // "by dateo" right-aligned on the last line, beside the descender
  const last = art.length - 1;
  art[last] = art[last].padEnd(width - 8) + 'by dateo';
  fs.writeFileSync(path.join(OUT, 'tyr-banner.txt'), art.join('\n') + '\n');
  const a7 = sevenBit(rows);
  a7[last] = a7[last].padEnd(width - 8) + 'by dateo';
  fs.writeFileSync(path.join(OUT, 'tyr-banner-ascii.txt'), a7.join('\n') + '\n');
}
// Compact: the symbol alone, 4 lines, name and endorsement beside it.
{
  const t = ['.##...', '.##...', '......', '######', '.##...', '.##...', '.##...', '..####'];
  const art = halfBlocks(t).map((l) => l.padEnd(8));
  art[1] += 'tyr';
  art[2] += 'by dateo';
  fs.writeFileSync(path.join(OUT, 'tyr-banner-compact.txt'), art.map((l) => l.replace(/\s+$/, '')).join('\n') + '\n');
}
console.log('written to', OUT);
