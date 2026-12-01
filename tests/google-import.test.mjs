// The import of the places saved in Google Maps (web/app.js, More options in the menu): the files of Google Takeout
// (Labeled places.json, Saved Places.json in both forms, the .csv of saved lists), the points in links of Google Maps,
// the merge into the saved places, and the files of a .zip (stored and deflated).
//   docker run --rm -v "$PWD":/w:ro -w /w node:24.21.0-alpine3.23 node --test tests/google-import.test.mjs
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const src = readFileSync(new URL("../web/app.js", import.meta.url), "utf8");
const body = (name) => {
  const a = src.indexOf(`function ${name}(`), b = src.indexOf("\n}\n", a);
  assert.ok(a > 0 && b > a, name);
  return (src.slice(a - 6, a) === "async " ? "async " : "") + src.slice(a, b + 2);
};
const line = (name) => {
  const m = new RegExp(`^const ${name} = .*;$`, "m").exec(src);
  assert.ok(m, name);
  return m[0];
};
const names = ["llOf", "googleUrlPoint", "csvRows", "googlePlaces", "mergeStars", "zipEntries"];
const F = new Function(`${["starKey", "GOOGLE_HOME", "GOOGLE_WORK"].map(line).join("\n")}\n${names.map(body).join("\n")}\nreturn { ${names.join(", ")} };`)();

test("the point in a link of Google Maps", () => {
  assert.deepEqual(F.googleUrlPoint("https://www.google.com/maps/search/47.376887,8.541694"), [8.54169, 47.37689]);
  assert.deepEqual(F.googleUrlPoint("https://www.google.com/maps/place/Kunsthaus/@47.3703,8.548,17z/data=!3m1"), [8.548, 47.3703]);
  assert.deepEqual(F.googleUrlPoint("https://www.google.com/maps/place/X/data=!4m6!3m5!1s0x0:0x0!8m2!3d46.948!4d7.4474"), [7.4474, 46.948]);
  assert.deepEqual(F.googleUrlPoint("http://maps.google.com/?q=-33.8568,151.2153"), [151.2153, -33.8568]);
  assert.deepEqual(F.googleUrlPoint("https://www.google.com/maps/search/47.37%2C+8.54"), [8.54, 47.37]);
  // a place by its id only, and odd ones: no point
  assert.equal(F.googleUrlPoint("https://www.google.com/maps/place/Caf%C3%A9+Z/data=!4m2!3m1!1s0x479aa0a8a8a8a8a8:0x1234abcd"), null);
  assert.equal(F.googleUrlPoint("http://maps.google.com/?cid=12345678901234567890"), null);
  assert.equal(F.googleUrlPoint("https://www.google.com/maps/search/0.0,0.0"), null);
  assert.equal(F.googleUrlPoint(""), null);
});

test("CSV: quotes, commas and line breaks in cells, CRLF, empty lines", () => {
  assert.deepEqual(F.csvRows('a,b\r\n"x, y","he said ""hi""\nthen"\r\n\r\n'), [["a", "b"], ["x, y", 'he said "hi"\nthen']]);
  assert.deepEqual(F.csvRows("a,b"), [["a", "b"]]);
});

test("Labeled places.json: home and work with their icons, other labels as pins", () => {
  const j = JSON.stringify({ type: "FeatureCollection", features: [
    { type: "Feature", geometry: { type: "Point", coordinates: [8.5417, 47.3769] }, properties: { name: "Home", address: "Bahnhofstrasse 1, 8001 Zürich" } },
    { type: "Feature", geometry: { type: "Point", coordinates: [7.4474, 46.948] }, properties: { name: "Arbeit", address: "Bundesplatz 3, Bern" } },
    { type: "Feature", geometry: { type: "Point", coordinates: [8.3093, 47.0502] }, properties: { name: "Gym", address: "Luzern" } },
  ] });
  const r = F.googlePlaces("﻿" + j);
  assert.equal(r.noPoint, 0);
  assert.deepEqual(r.places, [
    { name: "Home", detail: "Bahnhofstrasse 1, 8001 Zürich", ll: [8.5417, 47.3769], icon: "home" },
    { name: "Arbeit", detail: "Bundesplatz 3, Bern", ll: [7.4474, 46.948], icon: "work" },
    { name: "Gym", detail: "Luzern", ll: [8.3093, 47.0502], icon: "pin" },
  ]);
});

test("Saved Places.json, both forms: the name of the place, its address; a place at 0,0 counted, not added", () => {
  const now = JSON.stringify({ type: "FeatureCollection", features: [
    { type: "Feature", geometry: { type: "Point", coordinates: [8.548, 47.3703] },
      properties: { date: "2024-01-01T00:00:00Z", google_maps_url: "http://maps.google.com/?cid=1", location: { name: "Kunsthaus Zürich", address: "Heimplatz 1", country_code: "CH" } } },
    { type: "Feature", geometry: { type: "Point", coordinates: [0, 0] },
      properties: { google_maps_url: "http://maps.google.com/?cid=2", location: { name: "Lost" } } },
    { type: "Feature", geometry: { type: "Point", coordinates: [0, 0] },
      properties: { google_maps_url: "https://www.google.com/maps/search/46.0207,7.7491", location: { address: "Zermatt" } } },
  ] });
  const r = F.googlePlaces(now);
  assert.equal(r.noPoint, 1);
  assert.deepEqual(r.places, [
    { name: "Kunsthaus Zürich", detail: "Heimplatz 1", ll: [8.548, 47.3703] },
    { name: "Zermatt", detail: "", ll: [7.7491, 46.0207] },
  ]);
  const old = JSON.stringify({ type: "FeatureCollection", features: [
    { type: "Feature", geometry: { type: "Point", coordinates: [8.5, 47.3] },
      properties: { Title: "Old", "Google Maps URL": "x", Location: { "Business Name": "Café Old", Address: "Gasse 2", "Geo Coordinates": { Latitude: "47.3", Longitude: "8.5" } } } },
  ] });
  assert.deepEqual(F.googlePlaces(old).places, [{ name: "Café Old", detail: "Gasse 2", ll: [8.5, 47.3] }]);
});

test("a saved list (.csv): places with a point in their link, the others counted; the list as detail", () => {
  const csv = [
    "Title,Note,URL,Tags,Comment",
    'Dropped pin,,"https://www.google.com/maps/search/47.376887,8.541694",,',
    '"Café, Bar",nice,https://www.google.com/maps/place/Caf%C3%A9/data=!4m2!3m1!1s0x479aa0:0x1,,',
    'Bern,,"https://www.google.com/maps/place/Bern/@46.948,7.4474,13z",,',
    "",
  ].join("\n");
  const r = F.googlePlaces(csv, "Want to go");
  assert.equal(r.noPoint, 1);
  assert.deepEqual(r.places, [
    { name: "Dropped pin", detail: "Want to go", ll: [8.54169, 47.37689] },
    { name: "Bern", detail: "Want to go", ll: [7.4474, 46.948] },
  ]);
  // a header in another language is passed over the same way
  assert.equal(F.googlePlaces('Titel,Notiz,URL\nX,,"https://www.google.com/maps/search/1.5,2.5"\n').places.length, 1);
});

test("files of other kinds give nothing", () => {
  for (const t of ["", "{}", "{not json", '{"locations":[]}', "a,b\n1,2\n", "[1,2]"]) {
    assert.deepEqual(F.googlePlaces(t), { places: [], noPoint: 0 }, t);
  }
});

test("the merge: home and work first, places saved already and twice in the files once, the most kept", () => {
  const stars = [{ name: "Mine", detail: "", ll: [8.1, 47.1] }];
  const found = [
    { name: "A", detail: "", ll: [8.2, 47.2] },
    { name: "Mine too", detail: "", ll: [8.1, 47.1] },
    { name: "Home", detail: "", ll: [8.3, 47.3], icon: "home" },
    { name: "A again", detail: "", ll: [8.2, 47.2] },
    { name: "Mine again", detail: "", ll: [8.1, 47.1] },
  ];
  const m = F.mergeStars(stars, found, 10);
  assert.deepEqual(m.stars.map((x) => x.name), ["Mine", "Home", "A"]);
  assert.deepEqual([m.added, m.had, m.full], [2, 1, 0]);
  const f = F.mergeStars(stars, found, 2);
  assert.deepEqual(f.stars.map((x) => x.name), ["Mine", "Home"]);
  assert.deepEqual([f.added, f.had, f.full], [1, 1, 1]);
  assert.equal(stars.length, 1, "the list given stays as it was");
});

// a .zip of files, the first stored and the others deflated, with an extra field in a local header
async function zip(files) {
  const enc = new TextEncoder(), parts = [], dir = [];
  let off = 0;
  for (const [i, [name, text]] of files.entries()) {
    const raw = enc.encode(text), n = enc.encode(name), method = i === 0 ? 0 : 8;
    const data = method === 0 ? raw : new Uint8Array(await new Response(new Blob([raw]).stream().pipeThrough(new CompressionStream("deflate-raw"))).arrayBuffer());
    const extra = i === 1 ? new Uint8Array(7) : new Uint8Array(0);
    const h = new DataView(new ArrayBuffer(30));
    h.setUint32(0, 0x04034b50, true); h.setUint16(8, method, true); h.setUint32(18, data.length, true); h.setUint32(22, raw.length, true);
    h.setUint16(26, n.length, true); h.setUint16(28, extra.length, true);
    parts.push(new Uint8Array(h.buffer), n, extra, data);
    const c = new DataView(new ArrayBuffer(46));
    c.setUint32(0, 0x02014b50, true); c.setUint16(10, method, true); c.setUint32(20, data.length, true); c.setUint32(24, raw.length, true);
    c.setUint16(28, n.length, true); c.setUint32(42, off, true);
    dir.push(new Uint8Array(c.buffer), n);
    off += 30 + n.length + extra.length + data.length;
  }
  const size = dir.reduce((s, a) => s + a.length, 0);
  const e = new DataView(new ArrayBuffer(22));
  e.setUint32(0, 0x06054b50, true); e.setUint16(8, files.length, true); e.setUint16(10, files.length, true); e.setUint32(12, size, true); e.setUint32(16, off, true);
  return new Blob([...parts, ...dir, new Uint8Array(e.buffer)]);
}

test("the files of a .zip of Takeout, stored and deflated", async () => {
  const csv = 'Title,Note,URL\nPin,,"https://www.google.com/maps/search/47.1,8.1"\n';
  const big = JSON.stringify({ type: "FeatureCollection", features: Array.from({ length: 300 }, (_, i) => (
    { type: "Feature", geometry: { type: "Point", coordinates: [8 + i / 1000, 47] }, properties: { location: { name: `P${i}` } } })) });
  const z = await zip([["Takeout/Saved/Want to go.csv", csv], ["Takeout/Maps (your places)/Saved Places.json", big], ["Takeout/archive_browser.html", "<html>"]]);
  const items = await F.zipEntries(z);
  assert.deepEqual(items.map((x) => x.name), ["Takeout/Saved/Want to go.csv", "Takeout/Maps (your places)/Saved Places.json", "Takeout/archive_browser.html"]);
  assert.equal(await items[0].text(), csv);
  assert.equal(await items[1].text(), big);
  assert.equal(items[1].size, big.length);
  assert.equal(F.googlePlaces(await items[1].text()).places.length, 300);
  await assert.rejects(F.zipEntries(new Blob(["not a zip"])));
});
