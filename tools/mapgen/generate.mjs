// Territory Conquest world-map generator.
//
// Produces backend/internal/game/maps/world.json: 42 territories on 6
// continents with exact shared borders, label anchors, adjacency and sea
// routes. The map is generated once and committed; the backend embeds the
// JSON and serves it to the frontend through GET /api/map.
//
// Method: a jittered grid of small Voronoi cells is classified as land or
// sea using noisy continent blobs. Land cells are clustered into territories
// with a noisy k-means, territory and continent outlines are traced as the
// union of their cells, and border vertices are smoothed globally so that
// neighbouring territories always share identical edges.
//
// Usage: node generate.mjs [--preview out.svg]

import { Delaunay } from "d3-delaunay";
import { writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import path from "node:path";

const here = path.dirname(fileURLToPath(import.meta.url));
const OUT = path.resolve(here, "../../backend/internal/game/maps/world.json");

const W = 1400;
const H = 800;
const SPACING = 8.5;

// ---------------------------------------------------------------- random ---
function mulberry32(seed) {
  return function () {
    seed |= 0;
    seed = (seed + 0x6d2b79f5) | 0;
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}
const rand = mulberry32(20261108);

function makeNoise(seed) {
  const r = mulberry32(seed);
  const size = 256;
  const perm = new Uint8Array(size * 2);
  const vals = new Float32Array(size);
  for (let i = 0; i < size; i++) {
    perm[i] = i;
    vals[i] = r() * 2 - 1;
  }
  for (let i = size - 1; i > 0; i--) {
    const j = Math.floor(r() * (i + 1));
    [perm[i], perm[j]] = [perm[j], perm[i]];
  }
  for (let i = 0; i < size; i++) perm[i + size] = perm[i];
  const lattice = (x, y) => vals[perm[(perm[x & 255] + y) & 511]];
  const smooth = (t) => t * t * (3 - 2 * t);
  const value = (x, y) => {
    const xi = Math.floor(x);
    const yi = Math.floor(y);
    const tx = smooth(x - xi);
    const ty = smooth(y - yi);
    const a = lattice(xi, yi);
    const b = lattice(xi + 1, yi);
    const c = lattice(xi, yi + 1);
    const d = lattice(xi + 1, yi + 1);
    return a + (b - a) * tx + (c - a) * ty + (a - b - c + d) * tx * ty;
  };
  return (x, y, octaves = 4) => {
    let sum = 0;
    let amp = 1;
    let freq = 1;
    let norm = 0;
    for (let o = 0; o < octaves; o++) {
      sum += value(x * freq, y * freq) * amp;
      norm += amp;
      amp *= 0.5;
      freq *= 2;
    }
    return sum / norm;
  };
}
const coastNoise = makeNoise(7);
const borderNoise = makeNoise(99);

// ------------------------------------------------------------ continents ---
// Each continent is a union of ellipses [cx, cy, rx, ry, rotationDeg].
const CONTINENTS = [
  {
    id: "frostmarch",
    prefix: "frost",
    name: "Frostmarch",
    bonus: 5,
    count: 7,
    blobs: [
      [250, 150, 175, 85, -8],
      [380, 120, 110, 70, 10],
      [150, 225, 85, 70, 20],
      [440, 210, 70, 55, 0],
      [95, 120, 60, 30, -35],
    ],
    names: ["Rimeholt", "Glacierwatch", "Frostfall", "Hollow Pines", "Wolfsmere", "Skarnvik", "Pale Tundra"],
  },
  {
    id: "verdance",
    prefix: "verd",
    name: "The Verdance",
    bonus: 5,
    count: 8,
    blobs: [
      [255, 500, 125, 150, 12],
      [330, 640, 95, 75, -20],
      [175, 420, 75, 80, 0],
      [370, 460, 70, 85, 0],
      [150, 610, 70, 28, 40],
    ],
    names: [
      "Mossmere",
      "Thornwood",
      "Greenhollow",
      "Bramblegate",
      "Fernreach",
      "Willowdeep",
      "Canopy Crown",
      "Sundew Marsh",
    ],
  },
  {
    id: "ironspine",
    prefix: "iron",
    name: "Ironspine",
    bonus: 5,
    count: 8,
    blobs: [
      [720, 175, 165, 90, 5],
      [610, 255, 80, 70, 0],
      [855, 255, 90, 75, -10],
      [700, 300, 75, 55, 0],
      [800, 85, 70, 30, -15],
    ],
    names: [
      "Anvil Peaks",
      "Cinderforge",
      "Highcairn",
      "Quarrystone",
      "Bellhammer",
      "Greywatch",
      "Slatecliff",
      "Ironhold",
    ],
  },
  {
    id: "emberreach",
    prefix: "ember",
    name: "Emberreach",
    bonus: 4,
    count: 7,
    blobs: [
      [700, 525, 130, 120, -5],
      [790, 640, 85, 70, 25],
      [610, 440, 70, 60, 0],
      [690, 395, 45, 40, 0],
      [575, 600, 55, 30, 30],
    ],
    names: ["Ashen Dunes", "Scorchvale", "Kilnmouth", "Sunspire", "Obsidian Flats", "Dustcrown", "Pyreholm"],
  },
  {
    id: "duskwild",
    prefix: "dusk",
    name: "Duskwild",
    bonus: 4,
    count: 7,
    blobs: [
      [1110, 270, 150, 120, 15],
      [1240, 190, 90, 75, 0],
      [1010, 380, 85, 70, -15],
      [985, 240, 55, 55, 0],
      [1310, 330, 60, 28, 50],
    ],
    names: ["Gloamwood", "Nightbloom", "Ravenmoor", "Umbral Fen", "Shadeholt", "Twilight Steppe", "Moonhaven"],
  },
  {
    id: "azure_isles",
    prefix: "azure",
    name: "Azure Isles",
    bonus: 2,
    count: 5,
    blobs: [
      [1080, 600, 75, 52, -20],
      [1235, 560, 62, 48, 30],
      [1205, 690, 68, 45, -10],
      [990, 705, 52, 36, 15],
    ],
    names: ["Coralhaven", "Tidecrest", "Saltspire", "Pearlshoal", "Gullrock"],
  },
];

// Sea routes connect the nearest territories of two continents around two
// reference points.
const SEA_ROUTES = [
  ["frostmarch", [200, 260], "verdance", [190, 360]],
  ["frostmarch", [420, 250], "verdance", [370, 380]],
  ["frostmarch", [500, 180], "ironspine", [570, 190]],
  ["verdance", [420, 500], "emberreach", [570, 470]],
  ["verdance", [400, 650], "emberreach", [590, 600]],
  ["emberreach", [860, 630], "azure_isles", [1010, 620]],
  ["duskwild", [1060, 430], "azure_isles", [1090, 560]],
  ["duskwild", [1250, 300], "azure_isles", [1240, 520]],
  ["ironspine", [940, 300], "duskwild", [960, 300]],
];

function blobValue(blob, x, y) {
  const [cx, cy, rx, ry, rot] = blob;
  const a = (-rot * Math.PI) / 180;
  const dx = x - cx;
  const dy = y - cy;
  const lx = dx * Math.cos(a) - dy * Math.sin(a);
  const ly = dx * Math.sin(a) + dy * Math.cos(a);
  return 1 - Math.sqrt((lx / rx) ** 2 + (ly / ry) ** 2);
}

function classify(x, y) {
  const n = coastNoise(x / 75, y / 75, 5) * 0.6 + coastNoise(x / 22 + 40, y / 22, 2) * 0.08;
  let best = -1;
  let bestV = -Infinity;
  CONTINENTS.forEach((c, ci) => {
    for (const b of c.blobs) {
      const v = blobValue(b, x, y);
      if (v > bestV) {
        bestV = v;
        best = ci;
      }
    }
  });
  const margin = 18;
  if (x < margin || y < margin || x > W - margin || y > H - margin) return -1;
  return bestV + n > 0 ? best : -1;
}

// ----------------------------------------------------------------- cells ---
const sites = [];
for (let gy = 0; gy * SPACING < H + SPACING; gy++) {
  for (let gx = 0; gx * SPACING < W + SPACING; gx++) {
    const x = Math.min(W, Math.max(0, gx * SPACING + (rand() - 0.5) * SPACING * 0.9));
    const y = Math.min(H, Math.max(0, gy * SPACING + (rand() - 0.5) * SPACING * 0.9));
    sites.push([x, y]);
  }
}
const delaunay = Delaunay.from(sites);
const voronoi = delaunay.voronoi([0, 0, W, H]);
const N = sites.length;
const neighbors = Array.from({ length: N }, (_, i) => [...delaunay.neighbors(i)]);

const cont = new Int32Array(N);
for (let i = 0; i < N; i++) cont[i] = classify(sites[i][0], sites[i][1]);

// Remove land specks: keep only the largest components of each continent
// that are big enough to host a territory.
function components(member) {
  const comp = new Int32Array(N).fill(-1);
  const list = [];
  for (let i = 0; i < N; i++) {
    if (!member(i) || comp[i] !== -1) continue;
    const id = list.length;
    const stack = [i];
    const cells = [];
    comp[i] = id;
    while (stack.length) {
      const c = stack.pop();
      cells.push(c);
      for (const nb of neighbors[c]) {
        if (comp[nb] === -1 && member(nb) && member(c) && sameGroup(c, nb)) {
          comp[nb] = id;
          stack.push(nb);
        }
      }
    }
    list.push(cells);
  }
  return list;
  function sameGroup() {
    return true;
  }
}

CONTINENTS.forEach((_, ci) => {
  const comps = components((i) => cont[i] === ci);
  for (const cells of comps) {
    if (cells.length < 60) for (const c of cells) cont[c] = -1;
  }
});

// Fill inland lakes: sea components that do not reach the map edge become
// land of the continent that surrounds them.
for (const cells of componentsOf((i) => cont[i] === -1)) {
  const touchesEdge = cells.some((c) => {
    const [x, y] = sites[c];
    return x < 30 || y < 30 || x > W - 30 || y > H - 30;
  });
  if (touchesEdge || cells.length > 40) continue;
  const votes = new Map();
  for (const c of cells) for (const nb of neighbors[c]) if (cont[nb] >= 0) votes.set(cont[nb], (votes.get(cont[nb]) || 0) + 1);
  const target = [...votes].sort((a, b) => b[1] - a[1])[0]?.[0] ?? -1;
  for (const c of cells) cont[c] = target;
}

// ------------------------------------------------------------ territories ---
const region = new Int32Array(N).fill(-1);
const territories = [];

CONTINENTS.forEach((c, ci) => {
  const cells = [];
  for (let i = 0; i < N; i++) if (cont[i] === ci) cells.push(i);
  // k-means++ style deterministic initialisation: farthest point sampling.
  const centers = [sites[cells[Math.floor(rand() * cells.length)]].slice()];
  while (centers.length < c.count) {
    let bestCell = cells[0];
    let bestD = -1;
    for (const cell of cells) {
      const [x, y] = sites[cell];
      let d = Infinity;
      for (const [cx, cy] of centers) d = Math.min(d, (x - cx) ** 2 + (y - cy) ** 2);
      if (d > bestD) {
        bestD = d;
        bestCell = cell;
      }
    }
    centers.push(sites[bestCell].slice());
  }
  const assign = new Map();
  const dist = (cell, k) => {
    const [x, y] = sites[cell];
    const [cx, cy] = centers[k];
    const d = Math.sqrt((x - cx) ** 2 + (y - cy) ** 2);
    return d * (1 + 0.35 * borderNoise(x / 55 + k * 13.1, y / 55 - k * 7.7, 3));
  };
  for (let iter = 0; iter < 40; iter++) {
    for (const cell of cells) {
      let best = 0;
      let bestD = Infinity;
      for (let k = 0; k < centers.length; k++) {
        const d = dist(cell, k);
        if (d < bestD) {
          bestD = d;
          best = k;
        }
      }
      assign.set(cell, best);
    }
    const sum = centers.map(() => [0, 0, 0]);
    for (const [cell, k] of assign) {
      sum[k][0] += sites[cell][0];
      sum[k][1] += sites[cell][1];
      sum[k][2]++;
    }
    sum.forEach((s, k) => {
      if (s[2]) centers[k] = [s[0] / s[2], s[1] / s[2]];
    });
  }
  // Order territories west→east, north→south for stable naming.
  const order = centers
    .map((p, k) => ({ k, p }))
    .sort((a, b) => a.p[1] * 0.6 + a.p[0] - (b.p[1] * 0.6 + b.p[0]))
    .map((o) => o.k);
  const remap = new Map(order.map((k, idx) => [k, idx]));
  const base = territories.length;
  order.forEach((_, idx) => {
    territories.push({
      id: `${c.prefix}_${String(idx + 1).padStart(2, "0")}`,
      name: c.names[idx],
      continent: c.id,
      ci,
    });
  });
  for (const [cell, k] of assign) region[cell] = base + remap.get(k);
});

// Enforce territory connectivity: fragments are merged into the neighbouring
// territory of the same continent they touch the most, or sunk into the sea.
for (let pass = 0; pass < 5; pass++) {
  let changed = false;
  for (let t = 0; t < territories.length; t++) {
    const comps = componentsOf((i) => region[i] === t);
    if (comps.length <= 1) continue;
    comps.sort((a, b) => b.length - a.length);
    for (const frag of comps.slice(1)) {
      const votes = new Map();
      for (const c of frag)
        for (const nb of neighbors[c]) {
          const r = region[nb];
          if (r >= 0 && r !== t && territories[r].ci === territories[t].ci) votes.set(r, (votes.get(r) || 0) + 1);
        }
      let target = -1;
      let best = 0;
      for (const [r, v] of votes)
        if (v > best) {
          best = v;
          target = r;
        }
      for (const c of frag) {
        region[c] = target;
        if (target === -1) cont[c] = -1;
      }
      changed = true;
    }
  }
  if (!changed) break;
}

function componentsOf(member) {
  const seen = new Uint8Array(N);
  const out = [];
  for (let i = 0; i < N; i++) {
    if (!member(i) || seen[i]) continue;
    const stack = [i];
    seen[i] = 1;
    const cells = [];
    while (stack.length) {
      const c = stack.pop();
      cells.push(c);
      for (const nb of neighbors[c])
        if (!seen[nb] && member(nb)) {
          seen[nb] = 1;
          stack.push(nb);
        }
    }
    out.push(cells);
  }
  return out;
}

// --------------------------------------------------------------- geometry ---
const key = (p) => `${p[0].toFixed(4)},${p[1].toFixed(4)}`;
const verts = new Map(); // key -> [x, y]
const edgeCells = new Map(); // undirected edge key -> [{cell, a, b}]
const cellEdges = Array.from({ length: N }, () => []);

for (let i = 0; i < N; i++) {
  const poly = voronoi.cellPolygon(i);
  if (!poly) continue;
  for (let k = 0; k < poly.length - 1; k++) {
    const a = key(poly[k]);
    const b = key(poly[k + 1]);
    if (a === b) continue;
    verts.set(a, poly[k].slice());
    verts.set(b, poly[k + 1].slice());
    const ek = a < b ? `${a}|${b}` : `${b}|${a}`;
    if (!edgeCells.has(ek)) edgeCells.set(ek, []);
    edgeCells.get(ek).push({ cell: i, a, b });
    cellEdges[i].push({ a, b, ek });
  }
}

function otherCell(ek, cell) {
  const list = edgeCells.get(ek);
  for (const e of list) if (e.cell !== cell) return e.cell;
  return -1;
}

// Global boundary graph used for smoothing (territory borders + coastline).
const bAdj = new Map();
for (const [ek, list] of edgeCells) {
  const r0 = region[list[0].cell];
  const r1 = list.length > 1 ? region[list[1].cell] : -1;
  if (r0 === r1) continue;
  const { a, b } = list[0];
  if (!bAdj.has(a)) bAdj.set(a, new Set());
  if (!bAdj.has(b)) bAdj.set(b, new Set());
  bAdj.get(a).add(b);
  bAdj.get(b).add(a);
}
for (let iter = 0; iter < 3; iter++) {
  const next = new Map();
  for (const [v, nbs] of bAdj) {
    if (nbs.size !== 2) continue;
    const [n1, n2] = [...nbs];
    const p = verts.get(v);
    const p1 = verts.get(n1);
    const p2 = verts.get(n2);
    next.set(v, [p[0] * 0.5 + (p1[0] + p2[0]) * 0.25, p[1] * 0.5 + (p1[1] + p2[1]) * 0.25]);
  }
  for (const [v, p] of next) verts.set(v, p);
}

function traceLoops(member) {
  const out = new Map();
  for (let i = 0; i < N; i++) {
    if (!member(i)) continue;
    for (const e of cellEdges[i]) {
      const o = otherCell(e.ek, i);
      if (o !== -1 && member(o)) continue;
      if (!out.has(e.a)) out.set(e.a, []);
      out.get(e.a).push(e.b);
    }
  }
  const loops = [];
  for (const [start] of out) {
    while (out.get(start)?.length) {
      const loop = [start];
      let cur = out.get(start).pop();
      let guard = 0;
      while (cur !== start && guard++ < 100000) {
        loop.push(cur);
        const nx = out.get(cur);
        if (!nx || !nx.length) break;
        cur = nx.pop();
      }
      loops.push(loop);
    }
  }
  return loops;
}

const fmt = (n) => Math.round(n * 10) / 10;

// Drop near-collinear vertices only when they are not shared junctions;
// the same decision is made for both sides of a border because it only
// depends on the global boundary graph.
const keepVertex = new Map();
for (const [v, nbs] of bAdj) {
  if (nbs.size !== 2) {
    keepVertex.set(v, true);
    continue;
  }
  const [n1, n2] = [...nbs];
  const p = verts.get(v);
  const p1 = verts.get(n1);
  const p2 = verts.get(n2);
  const cross = Math.abs((p1[0] - p[0]) * (p2[1] - p[1]) - (p1[1] - p[1]) * (p2[0] - p[0]));
  const len = Math.hypot(p2[0] - p1[0], p2[1] - p1[1]);
  keepVertex.set(v, cross / Math.max(len, 1e-6) > 0.35);
}

function loopsToPath(loops) {
  return loops
    .map((loop) => {
      const pts = loop.filter((v) => keepVertex.get(v) !== false).map((v) => verts.get(v));
      return "M" + pts.map((p) => `${fmt(p[0])} ${fmt(p[1])}`).join("L") + "Z";
    })
    .join("");
}

// ------------------------------------------------------------ adjacency ---
const borderLen = new Map();
for (const [, list] of edgeCells) {
  if (list.length < 2) continue;
  const r0 = region[list[0].cell];
  const r1 = region[list[1].cell];
  if (r0 < 0 || r1 < 0 || r0 === r1) continue;
  const k = r0 < r1 ? `${r0}-${r1}` : `${r1}-${r0}`;
  const pa = verts.get(list[0].a);
  const pb = verts.get(list[0].b);
  borderLen.set(k, (borderLen.get(k) || 0) + Math.hypot(pa[0] - pb[0], pa[1] - pb[1]));
}
const adjacency = territories.map(() => new Set());
for (const [k, len] of borderLen) {
  if (len < 6) continue;
  const [a, b] = k.split("-").map(Number);
  adjacency[a].add(b);
  adjacency[b].add(a);
}

// Label anchor: the cell farthest (in cell steps) from the territory border.
function labelFor(t) {
  const cells = [];
  for (let i = 0; i < N; i++) if (region[i] === t) cells.push(i);
  const depth = new Map();
  const queue = [];
  for (const c of cells) {
    if (neighbors[c].some((nb) => region[nb] !== t)) {
      depth.set(c, 0);
      queue.push(c);
    }
  }
  for (let qi = 0; qi < queue.length; qi++) {
    const c = queue[qi];
    for (const nb of neighbors[c]) {
      if (region[nb] === t && !depth.has(nb)) {
        depth.set(nb, depth.get(c) + 1);
        queue.push(nb);
      }
    }
  }
  let cx = 0;
  let cy = 0;
  for (const c of cells) {
    cx += sites[c][0];
    cy += sites[c][1];
  }
  cx /= cells.length;
  cy /= cells.length;
  let best = cells[0];
  let bestScore = -Infinity;
  for (const c of cells) {
    const d = depth.get(c) ?? 0;
    const score = Math.min(d, 6) * 10 - Math.hypot(sites[c][0] - cx, sites[c][1] - cy) * 0.15;
    if (score > bestScore) {
      bestScore = score;
      best = c;
    }
  }
  return { x: fmt(sites[best][0]), y: fmt(sites[best][1]), area: cells.length };
}

// ------------------------------------------------------------ sea routes ---
function nearestTerritory(continentId, [px, py]) {
  let best = -1;
  let bestD = Infinity;
  for (let i = 0; i < N; i++) {
    const r = region[i];
    if (r < 0 || territories[r].continent !== continentId) continue;
    const d = (sites[i][0] - px) ** 2 + (sites[i][1] - py) ** 2;
    if (d < bestD) {
      bestD = d;
      best = r;
    }
  }
  return best;
}

function coastPoints(t) {
  const pts = [];
  for (let i = 0; i < N; i++) {
    if (region[i] !== t) continue;
    for (const e of cellEdges[i]) {
      const o = otherCell(e.ek, i);
      if (o === -1 || region[o] === -1) pts.push(verts.get(e.a));
    }
  }
  return pts;
}

const seaRoutes = [];
for (const [ca, pa, cb, pb] of SEA_ROUTES) {
  const ta = nearestTerritory(ca, pa);
  const tb = nearestTerritory(cb, pb);
  if (ta < 0 || tb < 0 || ta === tb) throw new Error(`bad sea route ${ca}-${cb}`);
  if (adjacency[ta].has(tb)) continue;
  const A = coastPoints(ta);
  const B = coastPoints(tb);
  let best = null;
  let bestD = Infinity;
  for (const p of A)
    for (const q of B) {
      const d = (p[0] - q[0]) ** 2 + (p[1] - q[1]) ** 2;
      if (d < bestD) {
        bestD = d;
        best = [p, q];
      }
    }
  adjacency[ta].add(tb);
  adjacency[tb].add(ta);
  seaRoutes.push({
    a: territories[ta].id,
    b: territories[tb].id,
    x1: fmt(best[0][0]),
    y1: fmt(best[0][1]),
    x2: fmt(best[1][0]),
    y2: fmt(best[1][1]),
  });
}

// Islands with no neighbours inside their own continent get linked to the
// nearest territory of the same continent by sea.
CONTINENTS.forEach((c) => {
  const ids = territories.map((t, i) => (t.continent === c.id ? i : -1)).filter((i) => i >= 0);
  const comps = [];
  const seen = new Set();
  for (const s of ids) {
    if (seen.has(s)) continue;
    const comp = [];
    const st = [s];
    seen.add(s);
    while (st.length) {
      const x = st.pop();
      comp.push(x);
      for (const y of adjacency[x])
        if (!seen.has(y) && territories[y].continent === c.id) {
          seen.add(y);
          st.push(y);
        }
    }
    comps.push(comp);
  }
  while (comps.length > 1) {
    const a = comps.shift();
    let best = null;
    let bestD = Infinity;
    comps.forEach((b, bi) => {
      for (const ta of a)
        for (const tb of b) {
          for (const p of coastPoints(ta))
            for (const q of coastPoints(tb)) {
              const d = (p[0] - q[0]) ** 2 + (p[1] - q[1]) ** 2;
              if (d < bestD) {
                bestD = d;
                best = { ta, tb, p, q, bi };
              }
            }
        }
    });
    adjacency[best.ta].add(best.tb);
    adjacency[best.tb].add(best.ta);
    seaRoutes.push({
      a: territories[best.ta].id,
      b: territories[best.tb].id,
      x1: fmt(best.p[0]),
      y1: fmt(best.p[1]),
      x2: fmt(best.q[0]),
      y2: fmt(best.q[1]),
    });
    const merged = comps.splice(best.bi, 1)[0];
    comps.unshift([...a, ...merged]);
  }
});

// ------------------------------------------------------------ validation ---
const errors = [];
if (territories.length !== 42) errors.push(`expected 42 territories, got ${territories.length}`);
territories.forEach((t, i) => {
  const cells = componentsOf((c) => region[c] === i);
  if (cells.length !== 1) errors.push(`${t.id} has ${cells.length} pieces`);
  if (adjacency[i].size === 0) errors.push(`${t.id} has no neighbours`);
  for (const j of adjacency[i]) if (!adjacency[j].has(i)) errors.push(`asymmetric ${t.id}`);
});
{
  const seen = new Set([0]);
  const st = [0];
  while (st.length) for (const y of adjacency[st.pop()]) if (!seen.has(y)) (seen.add(y), st.push(y));
  if (seen.size !== territories.length) errors.push(`graph not connected (${seen.size}/${territories.length})`);
}
if (errors.length) {
  console.error(errors.join("\n"));
  process.exit(1);
}

// ---------------------------------------------------------------- output ---
const out = {
  version: 1,
  name: "Aetheria",
  width: W,
  height: H,
  continents: CONTINENTS.map((c, ci) => ({
    id: c.id,
    name: c.name,
    bonus: c.bonus,
    path: loopsToPath(traceLoops((i) => region[i] >= 0 && territories[region[i]].ci === ci)),
  })),
  territories: territories.map((t, i) => {
    const label = labelFor(i);
    return {
      id: t.id,
      name: t.name,
      continent: t.continent,
      adjacent: [...adjacency[i]].map((j) => territories[j].id).sort(),
      path: loopsToPath(traceLoops((c) => region[c] === i)),
      label: { x: label.x, y: label.y },
    };
  }),
  seaRoutes,
};

writeFileSync(OUT, JSON.stringify(out, null, 1));
console.log(`wrote ${OUT} (${(JSON.stringify(out).length / 1024).toFixed(1)} KB)`);
for (const t of out.territories) console.log(`${t.id.padEnd(9)} ${t.name.padEnd(16)} ${t.adjacent.join(",")}`);

const previewIdx = process.argv.indexOf("--preview");
if (previewIdx > 0) {
  const palette = ["#7fb3d5", "#6aa84f", "#b7b7b7", "#e69138", "#8e7cc3", "#45b5aa"];
  const svg = [
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${W} ${H}" width="${W}" height="${H}">`,
    `<rect width="${W}" height="${H}" fill="#14202b"/>`,
    ...out.seaRoutes.map(
      (r) => `<line x1="${r.x1}" y1="${r.y1}" x2="${r.x2}" y2="${r.y2}" stroke="#cde" stroke-dasharray="6 5" stroke-width="2"/>`,
    ),
    ...out.territories.map((t) => {
      const ci = CONTINENTS.findIndex((c) => c.id === t.continent);
      return `<path d="${t.path}" fill="${palette[ci]}" stroke="#0b1118" stroke-width="1.5"/>`;
    }),
    ...out.continents.map((c) => `<path d="${c.path}" fill="none" stroke="#fff" stroke-width="2.5"/>`),
    ...out.territories.map(
      (t) =>
        `<text x="${t.label.x}" y="${t.label.y}" font-size="11" text-anchor="middle" fill="#000" font-family="sans-serif">${t.name}</text>`,
    ),
    `</svg>`,
  ].join("\n");
  writeFileSync(process.argv[previewIdx + 1], svg);
}
