// dec.js: exact decimal arithmetic over ROW's decimals, the twin of the Go
// package repani.com/dec, word for word. A Big is m x 10^-scale, m a BigInt
// of any size, for the arithmetic in between; decimal() narrows it to a
// row.js Decimal and refuses one beyond ROW's range, never rounding to make
// it fit: rounding is asked for, by round or div, half away from zero.

import { Decimal } from "/row.js";

const MAX_SCALE = 15;
const MAX_M = 2n ** 53n - 1n;
const pow10 = (n) => 10n ** BigInt(n);
const abs = (x) => (x < 0n ? -x : x);

export class Big {
  constructor(m, scale) { this.m = m; this.scale = scale; }

  at(s) { return this.m * pow10(s - this.scale); }
  // add is this + b, at the larger of their scales.
  add(b) { const s = Math.max(this.scale, b.scale); return new Big(this.at(s) + b.at(s), s); }
  // sub is this - b, at the larger of their scales.
  sub(b) { const s = Math.max(this.scale, b.scale); return new Big(this.at(s) - b.at(s), s); }
  // mul is this x b, exact: its scale is theirs added.
  mul(b) { return new Big(this.m * b.m, this.scale + b.scale); }
  neg() { return new Big(-this.m, this.scale); }
  // cmp compares by value, across scales: -1, 0 or 1.
  cmp(b) {
    const s = Math.max(this.scale, b.scale), x = this.at(s), y = b.at(s);
    return x < y ? -1 : x > y ? 1 : 0;
  }
  sign() { return this.m < 0n ? -1 : this.m > 0n ? 1 : 0; }
  // round is this at scale s, half away from zero; to a larger scale exact.
  round(s) { return s >= this.scale ? new Big(this.at(s), s) : new Big(divRound(this.m, pow10(this.scale - s)), s); }
  // div is this / b at scale s, rounded half away from zero.
  div(b, s) {
    if (b.m === 0n) throw new Error("dec: division by zero");
    return new Big(divRound(this.m * pow10(s + b.scale), b.m * pow10(this.scale)), s);
  }
  // decimal is this as a Decimal at its own scale; it throws beyond ROW's range.
  decimal() {
    if (this.scale > MAX_SCALE) throw new Error(`dec: ${this.text()} has scale ${this.scale}, beyond ROW's ${MAX_SCALE}`);
    if (abs(this.m) > MAX_M) throw new Error(`dec: ${this.text()} is beyond ROW's range`);
    return new Decimal(Number(this.m), this.scale);
  }
  // text is decimal text: digits, a point, scale digits: 90.00, -0.05, 1500.
  text() {
    let s = abs(this.m).toString();
    if (this.scale > 0) {
      s = s.padStart(this.scale + 1, "0");
      s = s.slice(0, s.length - this.scale) + "." + s.slice(s.length - this.scale);
    }
    return this.m < 0n ? "-" + s : s;
  }
}

function divRound(n, d) {
  const q = n / d, r = n % d;
  if (abs(2n * r) >= abs(d)) return (n < 0n) !== (d < 0n) ? q - 1n : q + 1n;
  return q;
}

// of is a Decimal as a Big; int an integer.
export const of = (d) => new Big(BigInt(d.mantissa), d.scale);
export const int = (n) => new Big(BigInt(n), 0);
// sum is the sum of xs, 0 when there are none.
export const sum = (xs) => xs.reduce((a, x) => a.add(x), int(0));
