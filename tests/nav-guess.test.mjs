// Navigation without fixes (guessPlan, guessAlong, tunnelNear, stepSpeed in web/app.js): in a tunnel the car goes on
// along the route at its last speed, from the last fix on the line, until fixes come back or the guess has gone far enough.
//   docker run --rm -v "$PWD":/w:ro -w /w node:24.21.0-alpine3.23 node --test tests/nav-guess.test.mjs
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const src = readFileSync(new URL("../web/app.js", import.meta.url), "utf8");
const part = (from, to) => {
  const a = src.indexOf(from), b = src.indexOf(to, a);
  assert.ok(a > 0 && b > a, `${from} in app.js`);
  return src.slice(a, b);
};
const { guessPlan, guessAlong, tunnelNear, stepSpeed, NAV } = new Function(`
${part("const NAV = {", "// \"In 150 metres, \"")}
${part("function tunnelNear(", "// No fix for a while")}
return { guessPlan, guessAlong, tunnelNear, stepSpeed, NAV };`)();

// a straight line of 20 km, a point every 100 m (cum: metres along at each point)
const cum = Array.from({ length: 201 }, (_, i) => i * 100);
// steps of Valhalla: from point i, km long, s seconds; 20 m/s for the first 10 km, then 10 m/s
const steps = [{ i: 0, km: 10, s: 500 }, { i: 100, km: 10, s: 1000 }, { i: 200, km: 0, s: 0 }];
const car = NAV.car.guess, reach = NAV.car.reach, total = cum[cum.length - 1];

test("on foot later, slower and shorter", () => {
  const walk = NAV.walk.guess;
  assert.ok(NAV.car.guess && NAV.bike.guess && walk);
  assert.equal(guessPlan(walk, 1000, 1.4, 6, steps, cum, [], total, NAV.walk.reach), null);
  const p = guessPlan(walk, 1000, 1.4, walk.after, steps, cum, [], total, NAV.walk.reach);
  assert.equal(p.max, 1000 + walk.maxM);
  assert.equal(guessAlong(p, 20), 1028);
  assert.ok(guessPlan(walk, 1000, 0.6, walk.after, steps, cum, [], total, NAV.walk.reach));
  assert.equal(guessPlan(walk, 1000, 0.3, walk.after, steps, cum, [], total, NAV.walk.reach), null);
  assert.ok(walk.acc < NAV.bike.guess.acc && NAV.bike.guess.acc < NAV.car.guess.acc);
});

test("on an open road the guess waits a few seconds; at a tunnel it starts at once", () => {
  assert.equal(guessPlan(car, 1000, 25, 3, steps, cum, [], total, reach), null);
  assert.ok(guessPlan(car, 1000, 25, car.after, steps, cum, [], total, reach));
  // a tunnel from 1050 m to 3000 m: the car was 50 m before it
  const tunnels = [[11, 30, 1950]];
  const p = guessPlan(car, 1000, 25, car.tunnel, steps, cum, tunnels, total, reach);
  assert.ok(p?.tunnel);
  // in it
  assert.ok(guessPlan(car, 2000, 25, car.tunnel, steps, cum, tunnels, total, reach)?.tunnel);
  // a tunnel far ahead does not count
  assert.equal(guessPlan(car, 1000, 25, car.tunnel, steps, cum, [[50, 60, 1000]], total, reach), null);
});

test("at the last speed; without one at the speed of the route there; standing, no guess", () => {
  assert.equal(guessPlan(car, 1000, 25, 6, steps, cum, [], total, reach).v, 25);
  assert.equal(guessPlan(car, 1000, null, 6, steps, cum, [], total, reach).v, 20);
  assert.equal(guessPlan(car, 12000, NaN, 6, steps, cum, [], total, reach).v, 10);
  assert.equal(guessPlan(car, 1000, 0, 6, steps, cum, [], total, reach), null);
  assert.equal(guessPlan(car, 1000, 0.5, 6, steps, cum, [], total, reach), null);
  assert.equal(guessPlan(car, null, 25, 6, steps, cum, [], total, reach), null);
});

test("along the line at that speed, from the last fix, up to its end", () => {
  const p = guessPlan(car, 1000, 25, 6, steps, cum, [], total, reach);
  assert.equal(guessAlong(p, 0), 1000);
  assert.equal(guessAlong(p, 6), 1150);
  assert.equal(guessAlong(p, 10), 1250);
  assert.ok(guessAlong(p, 61) > guessAlong(p, 60));
  assert.equal(guessAlong(p, 1e6), p.max);
});

test("it ends after maxM, short of a stop or the destination, or 1 km past a long tunnel", () => {
  assert.equal(guessPlan(car, 1000, 25, 6, steps, cum, [], total, reach).max, 1000 + car.maxM);
  // the destination (or the next stop) at 3 km: twice reach short of it, where fixes decide
  assert.equal(guessPlan(car, 1000, 25, 6, steps, cum, [], 3000, reach).max, 3000 - 2 * reach);
  // at the destination already: none
  assert.equal(guessPlan(car, 2950, 25, 6, steps, cum, [], 3000, reach), null);
  // a tunnel of 12 km (as the Gotthard road tunnel and longer): to 1 km past its end
  assert.equal(guessPlan(car, 1000, 25, 2, steps, cum, [[11, 130, 12000]], total, reach).max, 14000);
  // a short tunnel: maxM still
  assert.equal(guessPlan(car, 1000, 25, 2, steps, cum, [[11, 15, 400]], total, reach).max, 1000 + car.maxM);
});

test("tunnelNear and stepSpeed", () => {
  assert.deepEqual(tunnelNear([[11, 30, 1950]], cum, 1000, 100), [1100, 3000]);
  assert.equal(tunnelNear([[11, 30, 1950]], cum, 1000, 50), null);
  assert.equal(tunnelNear([[11, 30, 1950]], cum, 3100, 100), null);
  assert.equal(tunnelNear(undefined, cum, 1000, 100), null);
  assert.equal(stepSpeed(steps, cum, 0), 20);
  assert.equal(stepSpeed(steps, cum, 15000), 10);
  assert.equal(stepSpeed([{ i: 0, km: 1, s: 0 }], cum, 0), 0);
});

test("the page: a guess each second, coarse fixes ignored during it, the first fix after it not off the route", () => {
  // a step a second: the tick of the app when it comes (Android), else the timer of the page, not both
  assert.match(src, /nav\.watchdog = setInterval\(navTick, 1000\)/);
  assert.match(src, /addEventListener\("hmtick", \(\) => navTick\(true\)\)/);
  const fix = part("function onFix(pos)", "// stops: the stops still ahead");
  // coarse positions (the mobile network) count as no fix once GPS gave one, during a guess and after it
  assert.match(fix, /const precise = pos\.coords\.accuracy <= NAV\[route\.mode\]\.guess\.acc;\s*if \(nav\.precise && !precise\) return;\s*if \(precise\) nav\.precise = true;/);
  assert.ok(fix.indexOf("if (nav.precise && !precise) return;") < fix.indexOf("nav.fixT = nav.fixAt = Date.now()"), "before the fix counts");
  assert.match(src, /nav\.precise = false; \/\/ no fix of GPS yet/);
  assert.match(fix, /const p = snap\(ll, first, span, fix\)/);
  assert.match(fix, /const off = !first && !back && /);
  const check = part("function checkFix()", "document.addEventListener(\"visibilitychange\"");
  // the app gets fixes with the screen off, a browser does not
  assert.match(check, /if \(!shown && !IN_APP\)/);
  assert.match(check, /navUpdate\(snap\(pointAt\(along\), false\), null\)/);
  // the voice says "GPS signal lost" not in a tunnel; outside one as a guess starts, and not again as it ends
  assert.match(part("function gpsLost(on)", "function guessStart"), /if \(nav\.lostSaid !== nav\.fixAt && !tunnelNear\(nav\.d\.tunnels, [^)]*\)\) say1\(\.\.\.own\("gpsLost"\)\)/);
  assert.match(part("function guessStart()", "function guessEnd"), /if \(!plan\.tunnel\) \{\s*say1\(\.\.\.own\("gpsLost"\)\);\s*nav\.lostSaid = nav\.fixAt;/);
  // Preview drives at the speeds of the same steps
  assert.match(src, /const speedAt = \(\) => stepSpeed\(nav\.d\.steps, nav\.cum, nav\.simAlong\) \|\| 10;/);
});

// navTick with stand-ins: the timer of the page steps only while no tick of the app came for 1.5 s
test("the tick of the app and the timer of the page: one step a second, not two", () => {
  const body = part("function navTick(native)", "addEventListener(\"hmtick\"");
  let now = 0, steps = 0;
  const nav = {};
  const T0 = 1.8e12; // a clock of today
  const navTick = new Function("nav", "Date", "checkFix", `${body}; return navTick;`)(nav, { now: () => T0 + now }, () => steps++);
  navTick(); // the timer, no app
  assert.equal(steps, 1);
  now = 1000; navTick(true); // the app ticks
  now = 1100; navTick(); // the timer of the page waits
  now = 2000; navTick(true);
  now = 2200; navTick();
  assert.equal(steps, 3);
  now = 5000; navTick(); // the app stopped ticking: the timer again
  assert.equal(steps, 4);
  now = 6000; navTick(1); // an argument of a timer is no tick of the app
  assert.equal(steps, 5);
});
