// The place on the route for a fix of the location (snap in web/app.js) where the route passes the same place twice:
// road A goes north under the bridge of road B, a ramp turns right through 270 degrees and comes back onto B, which
// goes west over A. Under the bridge the traveller stays on A, and on the ramp the route stays the same.
//   docker run --rm -v "$PWD":/w:ro -w /w node:24.21.0-alpine3.23 node --test tests/nav-snap.test.mjs
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const src = readFileSync(new URL("../web/app.js", import.meta.url), "utf8");
const part = (from, to) => {
  const a = src.indexOf(from), b = src.indexOf(to, a);
  assert.ok(a > 0 && b > a, `${from} in app.js`);
  return src.slice(a, b);
};
const nav = {};
const { snap, flat, M } = new Function("nav", `
${part("const M = 111320;", "// prepare a route answer")}
${part("function snap(", "// the point at a distance along the line")}
${part("const headingGap =", "\n")}
return { snap, flat, M };`)(nav);

// metres east and north of a point → [lon, lat]
const at = (x, y) => [8 + x / (M * Math.cos((47 * Math.PI) / 180)), 47 + y / M];
// A from 300 m south of the bridge to 100 m north of it; the ramp, a circle of 50 m around (50, 100) clockwise
// from its west side to its south side; B west from there, over A at (0, 50)
const line = [];
for (let y = -300; y <= 100; y += 10) line.push(at(0, y));
for (let a = 10; a <= 270; a += 10) {
  const r = ((180 - a) * Math.PI) / 180;
  line.push(at(50 + 50 * Math.cos(r), 100 + 50 * Math.sin(r)));
}
for (let x = 40; x >= -300; x -= 10) line.push(at(x, 50));
const cum = [0];
for (let i = 1; i < line.length; i++) {
  const [ax, ay] = flat(line[i - 1], 47), [bx, by] = flat(line[i], 47);
  cum.push(cum[i - 1] + Math.hypot(bx - ax, by - ay));
}
const onA = (p) => p.along < 400, onB = (p) => p.along > 600;
// the fix of onFix: from the last fix on the line, `s` seconds before at v m/s (by car: off 45, accuracy 5)
const fixOf = (lastAlong, heading, v, s = 1) => ({ heading, miss: 45, ahead: lastAlong + 2 * v * s + 45 + 5 });

test("under the bridge on A: on A, also when the bridge is nearer", () => {
  Object.assign(nav, { d: { line }, cum, idx: 30 }); // at 300 m along, 50 m before the bridge
  const p = at(3, 51); // 3 m from A, 1 m from B
  assert.ok(onB(snap(p, false)), "the nearest part alone is B");
  assert.ok(onA(snap(p, false, null, fixOf(320, 0, 15))), "heading north at 15 m/s");
  assert.ok(onA(snap(p, false, null, fixOf(320, null, 0, 20))), "standing 20 s in a queue");
  assert.ok(onA(snap(p, false, null, fixOf(320, 270, 15))), "a heading of B, too far along for B");
});

test("on the ramp and then on B: the route goes on", () => {
  Object.assign(nav, { d: { line }, cum, idx: 40 });
  const ramp = snap(at(100, 101), false, null, fixOf(540, 175, 12)); // east side of the loop, heading south
  assert.ok(ramp.along > 450 && ramp.along < 600 && ramp.dist < 2, `on the ramp at ${ramp.along}`);
  Object.assign(nav, { idx: line.findIndex((_, i) => cum[i] > 630) });
  const b = snap(at(2, 51), false, null, fixOf(640, 270, 15)); // over A, heading west
  assert.ok(onB(b), `on B at ${b.along}`);
});

test("onFix gives snap the heading and how far along the traveller can be", () => {
  const fix = part("function onFix(pos)", "// stops: the stops still ahead");
  assert.match(fix, /const fix = first \|\| back \|\| nav\.lastAlong == null \? null/);
  assert.match(fix, /ahead: nav\.lastAlong \+ \(2 \* v \* Math\.max\(0, t - nav\.lastT\)\) \/ 1000 \+ cfg\.off \+ acc/);
  assert.match(fix, /const p = snap\(ll, first, span, fix\)/);
  // a new route starts with no fix along it
  assert.match(part("function navLoad(d)", "\n}\n"), /nav\.lastAlong = null;/);
});
