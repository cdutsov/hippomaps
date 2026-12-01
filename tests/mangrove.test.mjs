// Reviews for Mangrove signed on the device (web/mangrove.js): the key kept and used again, the payload, the JWT as the
// library of Mangrove writes it (server/review_test.go checks one signed here against the checks of the server).
// docker run --rm -v "$PWD":/r:ro -w /r node:24.21.0-alpine3.23 node --test 'tests/*.test.mjs'
import { test } from "node:test";
import assert from "node:assert/strict";
import { keypair, payload, publicPem, sign } from "../web/mangrove.js";

const memStore = () => { const m = new Map(); return { get: (k) => m.get(k) ?? null, set: (k, v) => m.set(k, v), m }; };
const unb64url = (s) => Buffer.from(s.replace(/-/g, "+").replace(/_/g, "/"), "base64");
const sub = "geo:52.44154,13.59291?q=Caf%C3%A9%20Wolf&u=50";

test("one key per device, kept as Mangrove keeps it", async () => {
  const store = memStore();
  const a = await keypair(store);
  const kept = JSON.parse(store.get("hm-mangrove-key"));
  assert.equal(kept.metadata, "Mangrove private key");
  assert.equal(kept.crv, "P-256");
  assert.ok(kept.d);
  const b = await keypair(store);
  assert.equal(await publicPem(b.publicKey), await publicPem(a.publicKey));
  // a broken key: a new one
  store.set("hm-mangrove-key", "{");
  const c = await keypair(store);
  assert.notEqual(await publicPem(c.publicKey), await publicPem(a.publicKey));
});

test("payload: stars as 0 to 100, text trimmed, metadata", () => {
  const p = payload({ sub, stars: 4, opinion: "  Gut. ", nickname: " Ana ", lang: "de", clientId: "https://hippomaps.ch", now: 1764600000500 });
  assert.deepEqual(p, { sub, iat: 1764600000, rating: 75, opinion: "Gut.", metadata: { client_id: "https://hippomaps.ch", nickname: "Ana", language: "de" } });
  assert.equal(payload({ sub, stars: 1 }).rating, 0);
  assert.equal(payload({ sub, stars: 5 }).rating, 100);
  const words = payload({ sub, stars: 0, opinion: "Nur Worte", nickname: "  " });
  assert.equal(words.rating, undefined);
  assert.deepEqual(words.metadata, {});
  assert.equal(payload({ sub, stars: 3, opinion: "   " }).opinion, undefined);
});

test("sign: a JWT ES256 with the public key in kid, verified with it", async () => {
  const keys = await keypair(memStore());
  const p = payload({ sub, stars: 5, opinion: "Sehr lecker. Ça va? 日本", now: 1764600000000 });
  const jwt = await sign(keys, p);
  const [h, b, s] = jwt.split(".");
  assert.ok(!/[+/=]/.test(jwt));
  const head = JSON.parse(unb64url(h).toString("utf8"));
  assert.equal(head.alg, "ES256");
  assert.match(head.kid, /^-----BEGIN PUBLIC KEY-----[A-Za-z0-9+/=]+-----END PUBLIC KEY-----$/);
  assert.equal(JSON.parse(head.jwk).kty, "EC");
  assert.deepEqual(JSON.parse(unb64url(b).toString("utf8")), p);
  const spki = Buffer.from(head.kid.replace(/-----[A-Z ]+-----/g, ""), "base64");
  const pub = await crypto.subtle.importKey("spki", spki, { name: "ECDSA", namedCurve: "P-256" }, false, ["verify"]);
  const sig = unb64url(s);
  assert.equal(sig.length, 64);
  assert.ok(await crypto.subtle.verify({ name: "ECDSA", hash: "SHA-256" }, pub, sig, new TextEncoder().encode(`${h}.${b}`)));
});
