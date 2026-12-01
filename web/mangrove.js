// Reviews of places for Mangrove (mangrove.reviews, CC BY 4.0), signed on the device as the library of Mangrove signs
// them (mangrove-reviews 0.17): an ECDSA P-256 key made on the first review and kept in the storage of the page (a JWK
// with metadata "Mangrove private key", the form mangrove.reviews imports), a JWT ES256 whose header names the public
// key (kid: PEM on one line; jwk). The server checks the review and passes it on (POST /api/review).

const ALG = { name: "ECDSA", namedCurve: "P-256" };
const KEY = "hm-mangrove-key";
const MARK = "Mangrove private key";

const b64 = (bytes) => {
  let s = "";
  for (const b of new Uint8Array(bytes)) s += String.fromCharCode(b);
  return btoa(s);
};
const b64url = (bytes) => b64(bytes).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
const textB64url = (s) => b64url(new TextEncoder().encode(s));

// keypair: the key of this device ({get, set} of the page storage), made and kept on the first call
export async function keypair(store) {
  try {
    const jwk = JSON.parse(store.get(KEY) || "null");
    if (jwk?.metadata === MARK && jwk.d) {
      const { metadata, ...k } = jwk;
      const privateKey = await crypto.subtle.importKey("jwk", k, ALG, true, ["sign"]);
      const { d, key_ops, ...pub } = k;
      const publicKey = await crypto.subtle.importKey("jwk", { ...pub, key_ops: ["verify"] }, ALG, true, ["verify"]);
      return { privateKey, publicKey };
    }
  } catch {}
  const keys = await crypto.subtle.generateKey(ALG, true, ["sign", "verify"]);
  const jwk = await crypto.subtle.exportKey("jwk", keys.privateKey);
  store.set(KEY, JSON.stringify({ ...jwk, metadata: MARK }));
  return keys;
}

export async function publicPem(publicKey) {
  return `-----BEGIN PUBLIC KEY-----${b64(await crypto.subtle.exportKey("spki", publicKey))}-----END PUBLIC KEY-----`;
}

// payload: a review of subject sub; stars 1 to 5 (0: none) as rating 0 to 100, the opinion, the name of the reviewer
export function payload({ sub, stars, opinion, nickname, lang, clientId, now = Date.now() }) {
  const p = { sub, iat: Math.floor(now / 1000) };
  if (stars >= 1 && stars <= 5) p.rating = (Math.round(stars) - 1) * 25;
  const text = (opinion || "").trim();
  if (text) p.opinion = text;
  const metadata = {};
  if (clientId) metadata.client_id = clientId;
  const name = (nickname || "").trim();
  if (name) metadata.nickname = name;
  if (lang) metadata.language = lang;
  p.metadata = metadata;
  return p;
}

// sign: the review as a JWT of Mangrove
export async function sign(keys, p) {
  const header = { alg: "ES256", typ: "JWT", kid: await publicPem(keys.publicKey), jwk: JSON.stringify(await crypto.subtle.exportKey("jwk", keys.publicKey)) };
  const data = `${textB64url(JSON.stringify(header))}.${textB64url(JSON.stringify(p))}`;
  const sig = await crypto.subtle.sign({ name: "ECDSA", hash: "SHA-256" }, keys.privateKey, new TextEncoder().encode(data));
  return `${data}.${b64url(sig)}`;
}
