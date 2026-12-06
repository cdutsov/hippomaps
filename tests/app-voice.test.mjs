// The navigation voice in the Android app: the page hands each sentence of the server voice to the app
// (window.hmVoice of android/app/src/main/assets/bridge.js), which plays it with other sound lowered
// (Voice.kt). Played by the WebView, a sentence over 5 s took the audio focus for good and music
// stopped. sayOne, appSay and hush are taken from web/app.js; the voice part of bridge.js likewise.
//   docker run --rm -v "$PWD":/w:ro -w /w node:24.21.0-alpine3.23 node --test tests/app-voice.test.mjs
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const app = readFileSync(new URL("../web/app.js", import.meta.url), "utf8");
const part = (src, from, to) => {
  const a = src.indexOf(from), b = src.indexOf(to, a);
  assert.ok(a > 0 && b > a, `${from} found`);
  return src.slice(a, b);
};
const sayOneSrc = part(app, "async function sayOne(", "\n// In the Android app");
const appSaySrc = part(app, "async function appSay(", "\n// speak says");
const hushSrc = part(app, "function hush() {", "\nconst clock");

const sound = new Uint8Array([73, 68, 51, 4, 0, 255, 0, 1, 2]); // the bytes the server voice sent
const b64 = Buffer.from(sound).toString("base64");

// the page with a fake app (voice: null in a browser) and a fake <audio>
function page(voice) {
  const played = [];
  const player = { src: "", paused: 0, play: async () => { played.push(player.src); }, pause() { player.paused++; } };
  const window = { hmVoice: voice };
  const env = new Function("window", "player", "fetch", `
    let sayN = 0, sayFormat = "mp3", hasSpeech = false;
    const nav = { muted: false }, STEP_LANG = "en";
    const fetchSay = () => Promise.resolve("blob:voice");
    const bestVoice = () => null, browserSay = async () => {}, played = async () => {};
    ${sayOneSrc}
    ${appSaySrc}
    ${hushSrc}
    return { sayOne: (t) => sayOne(t, "en", sayN), hush, n: () => sayN };`)(
    window, player, async (url) => {
      assert.equal(url, "blob:voice");
      return { arrayBuffer: async () => sound.buffer };
    });
  return { ...env, player, played };
}

test("in the app the app says the sentence; the WebView plays nothing", async () => {
  const calls = [];
  const p = page({ say: async (s) => { calls.push(s); return true; }, hush() { calls.push("hush"); } });
  await p.sayOne("In 300 meters, take the exit toward Zürich and keep right onto the A1.");
  assert.deepEqual(calls, [b64], "the sound as base64");
  assert.deepEqual(p.played, [], "no <audio> playback");
});

test("in the app a sentence the app cannot play is played by the page", async () => {
  const p = page({ say: async () => false, hush() {} });
  await p.sayOne("Turn left.");
  assert.deepEqual(p.played, ["blob:voice"]);
});

test("hush cuts off the voice of the app", () => {
  let hushed = 0;
  const p = page({ say: async () => true, hush() { hushed++; } });
  p.hush();
  assert.equal(hushed, 1);
  assert.equal(p.player.paused, 1);
});

test("in a browser the page plays the sentence as before", async () => {
  const p = page(undefined);
  await p.sayOne("Turn left.");
  assert.deepEqual(p.played, ["blob:voice"]);
  p.hush(); // no app: nothing to call
});

// the voice part of bridge.js, with its message channel
const bridge = readFileSync(new URL("../android/app/src/main/assets/bridge.js", import.meta.url), "utf8");
const voiceSrc = part(bridge, "const voice = (() => {", "\n  define(window, \"hmVoice\"");
function bridgeVoice() {
  const sent = [], handlers = {};
  const voice = new Function("send", "handlers", `let nextId = 1; ${voiceSrc}; return voice;`)((m) => sent.push(m), handlers);
  return { voice, sent, handlers };
}

test("bridge: say sends the sound and resolves with the answer of the app", async () => {
  const { voice, sent, handlers } = bridgeVoice();
  const a = voice.say("AAAA"), b = voice.say("BBBB");
  assert.deepEqual(sent, [{ type: "say", id: 1, sound: "AAAA" }, { type: "say", id: 2, sound: "BBBB" }]);
  handlers.said({ type: "said", id: 2, ok: false });
  handlers.said({ type: "said", id: 1, ok: true });
  assert.equal(await a, true);
  assert.equal(await b, false, "not played: the page plays it");
  assert.equal(await voice.say(""), false, "nothing to say");
});

test("bridge: hush tells the app and ends the sentences waiting", async () => {
  const { voice, sent } = bridgeVoice();
  const a = voice.say("AAAA");
  voice.hush();
  assert.deepEqual(sent.at(-1), { type: "hush" });
  assert.equal(await a, true);
});
