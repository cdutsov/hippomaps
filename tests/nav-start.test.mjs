// Start and Preview (navStart in web/app.js) set navigation up in one go. A wait in the middle (it awaited the
// screen lock) let End run before the watch of the location and the timers were started: they then ran on after
// navigation, and nothing stopped them.
//   docker run --rm -v "$PWD":/w:ro -w /w node:24.21.0-alpine3.23 node --test tests/nav-start.test.mjs
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const src = readFileSync(new URL("../web/app.js", import.meta.url), "utf8");
const a = src.indexOf("\nfunction navStart(sim) {"), b = src.indexOf("\n}\n", a);

test("navStart starts the watch and the timers without a wait before them", () => {
  assert.ok(a > 0 && b > a, "navStart found, not async");
  const body = src.slice(a, b);
  assert.doesNotMatch(body, /\bawait\b/);
  // what navStop ends (stopTracking) is started here
  assert.match(body, /nav\.watch = navigator\.geolocation\.watchPosition\(onFix/);
  assert.match(body, /nav\.watchdog = setInterval\(navTick/);
  assert.match(body, /nav\.timer = setInterval\(/);
  const stop = src.slice(src.indexOf("\nfunction stopTracking() {"), src.indexOf("\n}\n", src.indexOf("\nfunction stopTracking() {")));
  for (const k of ["clearWatch(nav.watch)", "clearInterval(nav.timer)", "clearInterval(nav.watchdog)"]) assert.ok(stop.includes(k), k);
});
// the screen lock (keepAwake): the browser answers later; navigation may be over by then
const keepAwake = (nav, wakeLock) => new Function("nav", "navigator", "document",
  `${src.slice(src.indexOf("async function keepAwake() {"), src.indexOf("\n}\n", src.indexOf("async function keepAwake() {")))}\n}\nreturn keepAwake;`)(nav, { wakeLock }, { visibilityState: "visible" });
const lockLater = () => {
  const w = { released: 0, give: null };
  const lock = { release: async () => { w.released++; }, addEventListener: (ev, fn) => { w.onRelease = fn; } };
  w.request = () => new Promise((ok) => { w.give = () => ok(lock); });
  w.lock = lock;
  return w;
};
test("the screen lock is kept while navigating, and let go by the browser", async () => {
  const nav = { on: true, lock: null }, w = lockLater();
  const done = keepAwake(nav, w)();
  w.give();
  await done;
  assert.equal(nav.lock, w.lock);
  w.onRelease(); // the page hidden
  assert.equal(nav.lock, null);
});
test("navigation ended before the browser gave the lock: the lock is released, the screen may sleep", async () => {
  const nav = { on: true, lock: null }, w = lockLater();
  const done = keepAwake(nav, w)();
  nav.on = false; // End
  w.give();
  await done;
  assert.equal(nav.lock, null);
  assert.equal(w.released, 1);
});
test("no screen lock in this browser: nothing kept", async () => {
  const nav = { on: true, lock: null };
  await keepAwake(nav, undefined)();
  assert.equal(nav.lock, null);
});

function navigation() {
  const block = (marker) => {
    const start = src.indexOf(marker);
    return src.slice(start, src.indexOf("\n}", start) + 2);
  };
  const nav = { on: true, first: true, off: 0, cum: [0, 1000], stops: [], spoken: new Set() };
  const route = { mode: "car", to: { ll: [8.19, 47.49] } };
  const updates = [], requests = [], announcements = [];
  const banner = { append() {}, querySelector: () => ({ replaceChildren() {} }) };
  let reply;
  const respond = (line) => { reply = { line, steps: [{ text: "Drive" }] }; };
  const onFix = new Function("nav", "route", "updates", "announcements", "navBanner", "fetch", `
    const NAV = { car: { acc: 60, off: 45, fixes: 3, reach: 50, away: true, guess: { acc: 100 } } };
    const net = {}, T = {}, navSign = {}, navThen = {}, navLanes = {}, navLimit = {};
    const empty = {}, ROUTE = "/api/route", STEP_LANG = "en";
    const snap = () => ({ heading: nav.d?.line.at(-1)[1] < nav.d?.line[0][1] ? 180 : 0, dist: 0, along: 990 });
    const gpsLost = () => {}, guessEnd = () => {}, arrivedNow = () => false, navUpdate = () => updates.push("guidance");
    const el = () => {}, hush = () => {}, setSource = () => {}, setTimeout = () => {};
    const navPosition = (ll, heading) => { nav.heading = heading; };
    const navLoad = (d) => { nav.d = d; };
    const preSayAll = () => {}, cacheRoute = () => {};
    const own = (s) => s, speak = (s) => announcements.push(s);
    ${block("const M = 111320;")};
    ${block("const metres =")};
    ${block("const headingGap =")};
    ${block("async function reroute(")}
    return onFix;
  `)(nav, route, updates, announcements, banner, async (url) => {
    requests.push(new URL(url, "https://example.test"));
    return { ok: true, json: async () => reply };
  });
  const fix = (heading, speed = 10, accuracy = 5) => onFix({ coords: { latitude: 47.48, longitude: 8.20, heading, speed, accuracy } });
  return { nav, updates, requests, announcements, respond, fix };
}

test("a southbound start on a northbound car route reroutes before giving guidance", async () => {
  const n = navigation();
  n.respond([[8.20, 47.48], [8.20, 47.48], [8.20, 47.47]]);
  n.fix(180);
  assert.equal(n.requests[0].searchParams.get("heading"), "180");
  assert.deepEqual(n.updates, []);
  await Promise.resolve();
  await Promise.resolve();
  assert.equal(n.nav.reverse, false);
  assert.deepEqual(n.updates, ["guidance"]);
  assert.equal(n.announcements.length, 1);
});

test("a reroute that still starts northbound keeps wrong-way guidance paused", async () => {
  const n = navigation();
  n.respond([[8.20, 47.48], [8.20, 47.49]]);
  n.fix(180);
  await Promise.resolve();
  await Promise.resolve();
  n.fix(null, 0);
  assert.equal(n.nav.reverse, true);
  assert.equal(n.nav.d, undefined);
  assert.deepEqual(n.updates, []);
  assert.deepEqual(n.announcements, []);
});

test("an aligned or stationary first fix keeps the planned route", () => {
  for (const [heading, speed] of [[359, 10], [180, 0]]) {
    const n = navigation();
    n.fix(heading, speed);
    assert.deepEqual(n.updates, ["guidance"]);
    assert.deepEqual(n.requests, []);
  }
});

test("turning back while still on the route triggers recalculation after three fixes", () => {
  const n = navigation();
  n.fix(0);
  n.fix(180);
  n.fix(180);
  assert.deepEqual(n.requests, []);
  n.fix(180);
  assert.equal(n.requests[0].searchParams.get("heading"), "180");
  assert.deepEqual(n.updates, ["guidance"]);
});

test("after a fix of GPS, positions of the mobile network count as none until GPS is back", () => {
  const n = navigation();
  n.fix(0, 10, 900); // before any fix of GPS a coarse one counts (a car park under ground)
  assert.deepEqual(n.updates, ["guidance"]);
  n.fix(0, 10, 8);
  const t = n.nav.fixT;
  n.fix(0, 10, 500); // in a tunnel: no update, no new time of a fix (GPS lost stays)
  n.fix(0, 10, 101);
  assert.deepEqual(n.updates, ["guidance", "guidance"]);
  assert.equal(n.nav.fixT, t);
  assert.equal(n.nav.lastFix.coords.accuracy, 8);
  n.fix(0, 10, 30); // GPS back
  assert.deepEqual(n.updates, ["guidance", "guidance", "guidance"]);
});
