// krypta.js -- every cryptographic construction Repani's pages use, the
// twin of repani.com/krypta, which embeds it (JS) and whose package
// comment and DESIGN.t say what each function is for and define it to the
// byte. The same vectors hold both (testdata/krypta.json).
//
//	derive(protocol, purpose, data, n)            n bytes: a key, an id, a hash, a MAC
//	seal(protocol, key, header, message)          the message sealed
//	open(protocol, key, header, sealed)           the message, or null
//	sealSIV(protocol, key, header, value)         OUR OWN; quietcasting's alone
//	openSIV(protocol, key, header, sealed)        the value, or null
//	random(n)                                     n random bytes
//	equal(a, b)                                   whether a and b are the same bytes
//
// Protocol and purpose are four lower-case ASCII letters or digits each;
// another form throws. Every byte string, given or answered, is a
// Uint8Array; every key is 16 bytes.
//
// JavaScript promises nothing about time: a page's keys are as safe as the
// page and the device it runs on, and code running beside it could time
// this arithmetic.

export const KEY_SIZE = 16;

const NONCE_SIZE = 16;
const TAG_SIZE = 16;
const SIV_TAG_SIZE = 12;
const OWN = ["nonc", "encr", "auth", "strm"]; // the purposes that are krypta's own

const te = new TextEncoder();

export function derive(protocol, purpose, data, n) {
  if (OWN.includes(purpose)) throw new Error(`krypta: purpose ${purpose} is krypta's own`);
  if (protocol === "trdg") throw new Error("krypta: protocol trdg is krypta's own");
  return under(protocol, purpose, bytes(data), n);
}

export function seal(protocol, key, header, message) {
  const nonce = under(protocol, "nonc", framed(key, header, message), NONCE_SIZE);
  return join(nonce, aeadSeal(under(protocol, "encr", key, KEY_SIZE), nonce, message, header));
}

export function open(protocol, key, header, sealed) {
  const encr = under(protocol, "encr", checkKey(key), KEY_SIZE);
  bytes(header);
  if (bytes(sealed).length < NONCE_SIZE + TAG_SIZE) return null;
  return aeadOpen(encr, sealed.subarray(0, NONCE_SIZE), sealed.subarray(NONCE_SIZE), header);
}

export function sealSIV(protocol, key, header, value) {
  const tag = under(protocol, "auth", framed(key, header, value), SIV_TAG_SIZE);
  return join(sivStream(protocol, key, header, tag, value), tag);
}

export function openSIV(protocol, key, header, sealed) {
  checkLabel(protocol, "auth");
  checkKey(key);
  bytes(header);
  const n = bytes(sealed).length - SIV_TAG_SIZE;
  if (n < 0) return null;
  const tag = sealed.subarray(n);
  const value = sivStream(protocol, key, header, tag, sealed.subarray(0, n));
  return equal(under(protocol, "auth", framed(key, header, value), SIV_TAG_SIZE), tag) ? value : null;
}

export function random(n) {
  return globalThis.crypto.getRandomValues(new Uint8Array(n));
}

export function equal(a, b) {
  if (bytes(a).length !== bytes(b).length) return false;
  let diff = 0;
  for (let i = 0; i < a.length; i++) diff |= a[i] ^ b[i];
  return diff === 0;
}

// sivStream is b XOR the keystream of header and tag.
function sivStream(protocol, key, header, tag, b) {
  const out = under(protocol, "strm", framed(key, header, tag), b.length);
  for (let i = 0; i < b.length; i++) out[i] ^= b[i];
  return out;
}

// framed is key, the header's length (4 bytes, little-endian), header and
// rest.
function framed(key, header, rest) {
  if (bytes(header).length > 0xFFFFFFFF) throw new Error("krypta: a header is at most 2^32 - 1 bytes");
  const len = new Uint8Array(4);
  new DataView(len.buffer).setUint32(0, header.length, true);
  return join(checkKey(key), len, header, bytes(rest));
}

function join(...parts) {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let off = 0;
  for (const p of parts) {
    out.set(p, off);
    off += p.length;
  }
  return out;
}

// under is n bytes of Ascon-CXOF128 over data under a protocol's purpose.
function under(protocol, purpose, data, n) {
  checkLabel(protocol, purpose);
  if (!Number.isInteger(n) || n < 0) throw new Error("krypta: a length is a whole number of bytes");
  return cxof(te.encode(protocol + "-" + purpose), data, n);
}

function checkLabel(protocol, purpose) {
  const four = (s) => typeof s === "string" && /^[a-z0-9]{4}$/.test(s);
  if (!four(protocol) || !four(purpose)) {
    throw new Error(`krypta: label ${protocol}-${purpose} is not four and four lower-case letters or digits`);
  }
}

function checkKey(key) {
  if (bytes(key).length !== KEY_SIZE) throw new Error("krypta: a key is 16 bytes");
  return key;
}

function bytes(b) {
  if (!(b instanceof Uint8Array)) throw new Error("krypta: bytes are a Uint8Array");
  return b;
}

// ---------------------------------------------------------------------
// Ascon (NIST SP 800-232): Ascon-CXOF128 and Ascon-AEAD128, the twin of
// krypta/internal/ascon, held to the official vectors. The state is five
// 64-bit words, each a BigInt.

const M64 = 0xFFFFFFFFFFFFFFFFn;
const CXOF_IV = 0x0000080000CC0004n;
const AEAD_IV = 0x00001000808C0001n;
const AEAD_RATE = 16;

function ld64(b, off) {
  return new DataView(b.buffer, b.byteOffset + off, 8).getBigUint64(0, true);
}
function st64(b, off, v) {
  new DataView(b.buffer, b.byteOffset + off, 8).setBigUint64(0, v & M64, true);
}
function rotr(x, n) {
  return ((x >> n) | (x << (64n - n))) & M64;
}

// round is one round of the Ascon-p permutation.
function asconRound(s, i) {
  s[2] ^= BigInt(0xf0 - i * 0x10 + i);
  s[0] ^= s[4]; s[4] ^= s[3]; s[2] ^= s[1];
  const t0 = (s[0] ^ M64) & s[1];
  const t1 = (s[1] ^ M64) & s[2];
  const t2 = (s[2] ^ M64) & s[3];
  const t3 = (s[3] ^ M64) & s[4];
  const t4 = (s[4] ^ M64) & s[0];
  s[0] ^= t1; s[1] ^= t2; s[2] ^= t3; s[3] ^= t4; s[4] ^= t0;
  s[1] ^= s[0]; s[0] ^= s[4]; s[3] ^= s[2]; s[2] ^= M64;
  s[0] ^= rotr(s[0], 19n) ^ rotr(s[0], 28n);
  s[1] ^= rotr(s[1], 61n) ^ rotr(s[1], 39n);
  s[2] ^= rotr(s[2], 1n) ^ rotr(s[2], 6n);
  s[3] ^= rotr(s[3], 10n) ^ rotr(s[3], 17n);
  s[4] ^= rotr(s[4], 7n) ^ rotr(s[4], 41n);
}
function p12(s) { for (let i = 0; i < 12; i++) asconRound(s, i); }
function p8(s) { for (let i = 4; i < 12; i++) asconRound(s, i); }

// cxof is outLen bytes of Ascon-CXOF128 over data under the
// customization string zb, bytes, here always a label's nine.
function cxof(zb, data, outLen) {
  const s = [CXOF_IV, 0n, 0n, 0n, 0n];
  p12(s);
  // The customization is framed by its own bit length, then absorbed
  // exactly like a message; after that CXOF is XOF.
  s[0] ^= BigInt(zb.length) * 8n;
  p12(s);
  hashAbsorb(s, zb);
  hashAbsorb(s, data);
  return hashSqueeze(s, outLen);
}

// hashAbsorb absorbs data: 10* padding into 8-byte blocks, p12 after
// every block.
function hashAbsorb(s, data) {
  const plen = (data.length + 8) & ~7;
  const padded = new Uint8Array(plen);
  padded.set(data);
  padded[data.length] = 0x01;
  for (let off = 0; off < plen; off += 8) {
    s[0] ^= ld64(padded, off);
    p12(s);
  }
}

// hashSqueeze returns outLen bytes: 8 bytes of s[0] per p12.
function hashSqueeze(s, outLen) {
  const out = new Uint8Array(outLen);
  const buf = new Uint8Array(8);
  let pos = 0;
  while (pos < outLen) {
    st64(buf, 0, s[0]);
    const n = Math.min(outLen - pos, 8);
    out.set(buf.subarray(0, n), pos);
    pos += n;
    if (pos < outLen) p12(s);
  }
  return out;
}

// aeadSeal encrypts and authenticates pt with associated data ad,
// returning ciphertext||tag (pt.length + 16 bytes).
function aeadSeal(key, nonce, pt, ad) {
  const k0 = ld64(key, 0), k1 = ld64(key, 8);
  const s = [AEAD_IV, k0, k1, ld64(nonce, 0), ld64(nonce, 8)];
  p12(s);
  s[3] ^= k0; s[4] ^= k1;
  aeadAbsorbAD(s, ad);
  const out = new Uint8Array(pt.length + TAG_SIZE);
  // Encrypt full 16-byte blocks.
  let pos = 0;
  while (pt.length - pos >= AEAD_RATE) {
    s[0] ^= ld64(pt, pos);
    s[1] ^= ld64(pt, pos + 8);
    st64(out, pos, s[0]);
    st64(out, pos + 8, s[1]);
    p8(s);
    pos += AEAD_RATE;
  }
  // Final partial block with 10* padding.
  const buf = new Uint8Array(AEAD_RATE);
  buf.set(pt.subarray(pos));
  buf[pt.length - pos] = 0x01;
  s[0] ^= ld64(buf, 0);
  s[1] ^= ld64(buf, 8);
  st64(buf, 0, s[0]);
  st64(buf, 8, s[1]);
  out.set(buf.subarray(0, pt.length - pos), pos);
  aeadFinalize(s, k0, k1, out, pt.length);
  return out;
}

// aeadOpen decrypts and authenticates ciphertext||tag. Returns the
// plaintext, or null if authentication fails.
function aeadOpen(key, nonce, ciphertext, ad) {
  const ct = ciphertext.subarray(0, ciphertext.length - TAG_SIZE);
  const tag = ciphertext.subarray(ciphertext.length - TAG_SIZE);
  const k0 = ld64(key, 0), k1 = ld64(key, 8);
  const s = [AEAD_IV, k0, k1, ld64(nonce, 0), ld64(nonce, 8)];
  p12(s);
  s[3] ^= k0; s[4] ^= k1;
  aeadAbsorbAD(s, ad);
  const pt = new Uint8Array(ct.length);
  let pos = 0;
  while (ct.length - pos >= AEAD_RATE) {
    const c0 = ld64(ct, pos), c1 = ld64(ct, pos + 8);
    st64(pt, pos, s[0] ^ c0);
    st64(pt, pos + 8, s[1] ^ c1);
    s[0] = c0; s[1] = c1;
    p8(s);
    pos += AEAD_RATE;
  }
  const t = ct.length - pos;
  const keystream = new Uint8Array(AEAD_RATE);
  st64(keystream, 0, s[0]);
  st64(keystream, 8, s[1]);
  for (let i = 0; i < t; i++) pt[pos + i] = keystream[i] ^ ct[pos + i];
  const pad = new Uint8Array(AEAD_RATE);
  pad.set(pt.subarray(pos, pos + t));
  pad[t] = 0x01;
  s[0] ^= ld64(pad, 0);
  s[1] ^= ld64(pad, 8);
  const computed = new Uint8Array(TAG_SIZE);
  aeadFinalize(s, k0, k1, computed, 0);
  if (!equal(computed, tag)) return null;
  return pt;
}

function aeadAbsorbAD(s, ad) {
  if (ad.length > 0) {
    let pos = 0;
    while (ad.length - pos >= AEAD_RATE) {
      s[0] ^= ld64(ad, pos);
      s[1] ^= ld64(ad, pos + 8);
      p8(s);
      pos += AEAD_RATE;
    }
    const buf = new Uint8Array(AEAD_RATE);
    buf.set(ad.subarray(pos));
    buf[ad.length - pos] = 0x01;
    s[0] ^= ld64(buf, 0);
    s[1] ^= ld64(buf, 8);
    p8(s);
  }
  // Domain separation between AD and plaintext.
  s[4] ^= 0x8000000000000000n;
}

function aeadFinalize(s, k0, k1, dst, off) {
  s[2] ^= k0; s[3] ^= k1;
  p12(s);
  s[3] ^= k0; s[4] ^= k1;
  st64(dst, off, s[3]);
  st64(dst, off + 8, s[4]);
}
