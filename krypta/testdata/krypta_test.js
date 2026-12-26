// krypta_test.js -- runs krypta.js in a browser against krypta.json and
// the official Ascon vectors; js_test.go drives it.
import * as krypta from "/krypta.js";
import { cxof, aeadSeal, aeadOpen } from "/opened.js";

const hex = (s) => Uint8Array.from((s.match(/../g) ?? []).map((b) => parseInt(b, 16)));
const toHex = (b) => b && Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");

// kat reads an official file into its records, each {Field: "HEX", ...}.
async function kat(name) {
  const text = await (await fetch("/kat/" + name)).text();
  return text.split(/\n\s*\n/).filter((b) => b.trim()).map((b) =>
    Object.fromEntries(b.trim().split("\n").map((l) => l.split("=").map((x) => x.trim().toLowerCase()))));
}

export async function run() {
  const fails = [];
  let count = 0;
  const check = (what, got, want) => {
    count++;
    if (got !== want) fails.push(`${what}: got ${got}, want ${want}`);
  };
  const throws = (what, f) => {
    let threw = false;
    try { f(); } catch { threw = true; }
    check(what, threw, true);
  };

  for (const v of await kat("LWC_CXOF_KAT_128_512.txt")) {
    check(`CXOF ${v.count}`, toHex(cxof(hex(v.z), hex(v.msg), 64)), v.md);
  }
  for (const v of await kat("LWC_AEAD_KAT_128_128.txt")) {
    const [key, nonce, pt, ad] = [v.key, v.nonce, v.pt, v.ad].map(hex);
    const ct = aeadSeal(key, nonce, pt, ad);
    check(`AEAD seal ${v.count}`, toHex(ct), v.ct);
    check(`AEAD open ${v.count}`, toHex(aeadOpen(key, nonce, ct, ad)), v.pt);
    ct[0] ^= 1;
    check(`AEAD forged ${v.count}`, aeadOpen(key, nonce, ct, ad), null);
  }

  const own = await (await fetch("/testdata/krypta.json")).json();
  own.derive.forEach((v, i) =>
    check(`derive ${i}`, toHex(krypta.derive(v.protocol, v.purpose, hex(v.data), v.out.length / 2)), v.out));
  for (const [name, seal, open] of [["seal", krypta.seal, krypta.open], ["siv", krypta.sealSIV, krypta.openSIV]]) {
    own[name].forEach((v, i) => {
      const key = hex(v.key), header = hex(v.header);
      const sealed = seal(v.protocol, key, header, hex(v.message));
      check(`${name} ${i}`, toHex(sealed), v.sealed);
      check(`${name} ${i} opened`, toHex(open(v.protocol, key, header, sealed)), v.message);
      sealed[i % sealed.length] ^= 1;
      check(`${name} ${i} forged`, open(v.protocol, key, header, sealed), null);
    });
  }

  // 58 checks from here.
  const none = new Uint8Array(0), key = new Uint8Array(16);
  const seals = [["seal", krypta.seal], ["open", krypta.open], ["sealSIV", krypta.sealSIV], ["openSIV", krypta.openSIV]];
  for (const name of ["", "abc", "abcde", "Abcd", "ab-d", "abc\n", undefined]) { // 7 x 6
    throws(`derive's protocol ${name}`, () => krypta.derive(name, "hash", none, 16));
    throws(`derive's purpose ${name}`, () => krypta.derive("test", name, none, 16));
    for (const [what, f] of seals) throws(`${what} ${name}`, () => f(name, key, none, none));
  }
  for (const purpose of ["nonc", "encr", "auth", "strm"]) { // 4
    throws(`derive's ${purpose}`, () => krypta.derive("test", purpose, none, 16));
  }
  throws("derive's trdg", () => krypta.derive("trdg", "hash", none, 16));
  throws("derive of a string", () => krypta.derive("test", "hash", "text", 16));
  for (const [what, f] of seals) throws(`${what} short key`, () => f("test", new Uint8Array(15), none, none)); // 4
  check("open too short", krypta.open("test", key, none, new Uint8Array(31)), null);
  check("openSIV too short", krypta.openSIV("test", key, none, new Uint8Array(11)), null);
  check("equal", krypta.equal(hex("0102"), hex("0102")), true);
  check("not equal", krypta.equal(hex("0102"), hex("0103")), false);
  check("another length", krypta.equal(hex("0102"), hex("01")), false);
  check("random", krypta.random(16).length === 16 && !krypta.equal(krypta.random(16), krypta.random(16)), true);
  return { fails, count, exports: Object.keys(krypta).sort() };
}
