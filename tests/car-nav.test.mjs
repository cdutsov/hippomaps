// Navigation for the car screen of the Android app (Android Auto): web/app.js gives each state of the trip
// (navStateOf) and the line of each route (carRouteOf) to window.hmCar, which the bridge of the app
// (android/app/src/main/assets/bridge.js) sends to the app as navstate and navroute.
//   docker run --rm -v "$PWD":/w:ro -w /w node:24.21.0-alpine3.23 node --test tests/car-nav.test.mjs
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const src = readFileSync(new URL("../web/app.js", import.meta.url), "utf8");
const bridge = readFileSync(new URL("../android/app/src/main/assets/bridge.js", import.meta.url), "utf8");
const fn = (name) => {
  const a = src.indexOf(`\nfunction ${name}(`);
  assert.ok(a > 0, name);
  return src.slice(a, src.indexOf("\n}\n", a) + 3);
};

test("navUpdate gives the state of the trip and navLoad the route to the car", () => {
  assert.match(fn("navUpdate"), /carOut\("state", navStateOf\(next, instr, toNext, toNextS, left, s, at, heading, \(nav\.d\.left \|\| \[\]\)\.some\(/);
  assert.match(fn("navLoad"), /carOut\("route", carRouteOf\(d\)\)/);
});

test("the state of the trip: the turn ahead, metres and seconds rounded, the position", () => {
  const navStateOf = new Function(`${fn("navStateOf")}\nreturn navStateOf;`)();
  const next = { type: 26, roundabout: 2, lanes: [{ d: 2 }, { d: 64, a: 64 }] };
  assert.deepEqual(navStateOf(next, "Hauptstrasse", 349.6, 21.4, 12345.4, 900.6, [8.5400004, 47.3779996], 87.6), {
    type: 26, instr: "Hauptstrasse", exit: 2, lanes: [{ d: 2 }, { d: 64, a: 64 }],
    toNext: 350, toNextS: 21, left: 12345, secs: 901, at: [8.54, 47.378], heading: 88, keepLeft: false,
  });
  assert.equal(navStateOf(next, "Hauptstrasse", 1, 1, 1, 1, [-0.1, 51.5], 0, true).keepLeft, true); // London: roundabouts clockwise
  const plain = navStateOf({ type: 10 }, "Bahnhofstrasse", 10, 2, 10, 2, [1, 2], undefined);
  assert.equal(plain.exit, 0);
  assert.deepEqual(plain.lanes, []);
  assert.equal(plain.heading, 0);
});

test("carOut does nothing in a browser and survives a failing app", () => {
  const carOut = new Function("window", `${fn("carOut")}\nreturn carOut;`);
  assert.doesNotThrow(() => carOut({})("state", {}));
  const got = [];
  carOut({ hmCar: { state: (o) => got.push(o) } })("state", { type: 1 });
  assert.deepEqual(got, [{ type: 1 }]);
  assert.doesNotThrow(() => carOut({ hmCar: { state: () => { throw new Error("gone"); } } })("state", {}));
});

test("the route for the car: the line, the destination, the styles of day and night, MapLibre of the page", () => {
  const carRouteOf = new Function("root", "LANG", "route", "import_meta_url", `${fn("carRouteOf")}${fn("carMapOf").replace("import.meta.url", "import_meta_url")}\nreturn carRouteOf;`)(
    { dataset: { tiles: "https://hippomaps.ch", key: "k" } }, "de", { to: { label: "Bern" } }, "https://hippomaps.ch/static/app.js?v=1");
  const r = carRouteOf({ line: [[8.123456, 47.987654], [8.2, 47.9]] });
  assert.deepEqual(r.line, [[8.12346, 47.98765], [8.2, 47.9]]);
  assert.equal(r.to, "Bern");
  assert.equal(r.day, "https://hippomaps.ch/v1/k/maps/styles/driving.json?lang=de");
  assert.equal(r.night, "https://hippomaps.ch/v1/k/maps/styles/dark.json?lang=de");
  // the same MapLibre as the page imports (a new version changes both)
  const imported = src.match(/from "\.\/vendor\/(maplibre-gl-[0-9.]+)\/maplibre-gl\.mjs"/)[1];
  assert.equal(r.lib, `https://hippomaps.ch/static/vendor/${imported}/maplibre-gl.mjs`);
});

test("the bridge of the app sends them as navstate and navroute", () => {
  assert.match(bridge, /define\(window, "hmCar"/);
  assert.match(bridge, /state: \(o\) => send\(\{ type: "navstate", \.\.\.o \}\)/);
  assert.match(bridge, /route: \(o\) => send\(\{ type: "navroute", \.\.\.o \}\)/);
});

test("without a route the car map gets the styles and the last location of the phone, at the start and after navigation", () => {
  const make = (navAt, lastMe) => new Function("root", "LANG", "nav", "LAST_ME", "import_meta_url",
    `${fn("carIdleOf")}${fn("carMapOf").replace("import.meta.url", "import_meta_url")}\nreturn carIdleOf;`)(
    { dataset: { tiles: "https://api.example", key: "k" } }, "en", { at: navAt }, lastMe, "https://hippomaps.ch/static/app.js")();
  const idle = make(null, [47.3769, 8.5417]); // LAST_ME is lat,lon
  assert.deepEqual(idle.line, []);
  assert.equal(idle.to, "");
  assert.deepEqual(idle.at, [8.5417, 47.3769]);
  assert.equal(idle.day, "https://api.example/v1/k/maps/styles/driving.json?lang=en");
  assert.deepEqual(make([7.4474512, 46.9479734], [47.3769, 8.5417]).at, [7.44745, 46.94797]); // where navigation ended
  assert.equal(make(null, null).at, null);
  assert.match(src, /\nif \(window\.hmCar\) carOut\("route", carIdleOf\(\)\);\n/);
  assert.match(fn("navStop"), /carOut\("route", carIdleOf\(\)\)/);
});
