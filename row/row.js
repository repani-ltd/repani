// row.js: ROW (repani.com/row) in JavaScript, beside the Go one. The
// reference is ROW.t; both implementations pass the same vectors
// (testdata/vectors.json). ES module, no dependencies.
//
// Values: null, boolean, number (an int), Decimal, Float, Day, Date
// (a datetime, UTC), TimeOfDay, Duration, string, Uint8Array, and
// Array (a row).

// RowError is a failure with its ROW.t code (R, T or V), the path of the
// item at fault (null when there is none), and where it was found: offset
// in bytes (-1 when not in bytes), line in text (0 when not in text). msg
// is the message alone, without them.
export class RowError extends Error {
  constructor(code, path, offset, line, msg) {
    path = path && path.length ? [...path] : null;
    const where = (path ? ` at ${path.join(".")}` : "") + (line > 0 ? `, line ${line}` : offset >= 0 ? `, byte ${offset}` : "");
    super(`row: ${code}${where}: ${msg}`);
    this.name = "RowError";
    this.code = code;
    this.path = path;
    this.offset = offset;
    this.line = line;
    this.msg = msg;
  }
}

// The value classes; toString is each one's canonical text (ROW.t 6.5).

// Decimal is mantissa x 10^-scale; the scale is part of the value.
export class Decimal {
  constructor(mantissa, scale) { this.mantissa = mantissa; this.scale = scale; }
  toString() { return str(this); }
}
// Float is a finite IEEE 754 binary64 number: a JavaScript number
// cannot say whether it is an int or a float, so floats are wrapped.
export class Float {
  constructor(value) { this.value = value; }
  toString() { return str(this); }
}
// Day is a date: days since 1970-01-01, proleptic Gregorian.
export class Day {
  constructor(days) { this.days = days; }
  toString() { return str(this); }
}
// TimeOfDay is milliseconds after midnight, no zone.
export class TimeOfDay {
  constructor(ms) { this.ms = ms; }
  toString() { return str(this); }
}
// Duration is a signed number of milliseconds.
export class Duration {
  constructor(ms) { this.ms = ms; }
  toString() { return str(this); }
}

const MAX_STR = 127, BYTES = 0x80, MAX_BYTES = 63;
const NONE = 0xc0, FALSE = 0xc1, TRUE = 0xc2, INT = 0xc3, FLT = 0xc4, DATE = 0xc5, DT = 0xc6, TIME = 0xc7, DUR = 0xc8;
const LSTR = 0xc9, LBYTES = 0xca, LROW = 0xcb, DEC = 0xd0, SROW = 0xe0, MAX_SROW = 15;
const MAX_INT = Number.MAX_SAFE_INTEGER; // 2^53-1
const MAX_SCALE = 15, MIN_DAY = -719162, MAX_DAY = 2932896;
const MIN_DT = -62135596800000, MAX_DT = 253402300799999, MAX_TIME = 86399999;
const MAX_VARINT = 8, MAX_DEPTH = 4, DAY_MS = 86400000;

const te = new TextEncoder();
// ignoreBOM: a string's first U+FEFF is its own, not a mark to drop.
const td = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true });

// fail is an error with no place yet. What finds a fault says what is
// wrong; whoever knows where it stands -- decode, walk, read -- adds the
// path, and the offset or the line, with place, once.
const fail = (code, msg) => new RowError(code, null, -1, 0, msg);
const place = (e, path, offset, line) => (e instanceof RowError ? new RowError(e.code, path, offset, line, e.msg) : e);
const inInt = Number.isSafeInteger;

// A string holding a lone surrogate is no UTF-8 text.
function validUTF16(s) {
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i);
    if (c >= 0xd800 && c <= 0xdbff) {
      const n = s.charCodeAt(i + 1);
      if (!(n >= 0xdc00 && n <= 0xdfff)) return false;
      i++;
    } else if (c >= 0xdc00 && c <= 0xdfff) return false;
  }
  return true;
}

// typeName is a value's name in the tag registry, "" for one that is not
// a value.
export function typeName(v) {
  if (v === null) return "none";
  if (typeof v === "boolean") return "bool";
  if (typeof v === "number") return Number.isInteger(v) ? "int" : ""; // 1.5 is a Float's
  if (typeof v === "string") return "str";
  if (v instanceof Decimal) return "dec";
  if (v instanceof Float) return "f64";
  if (v instanceof Day) return "date";
  if (v instanceof Date) return "utc";
  if (v instanceof TimeOfDay) return "time";
  if (v instanceof Duration) return "dur";
  if (v instanceof Uint8Array) return "bin";
  if (Array.isArray(v)) return "row";
  return "";
}

// check is the one check of a value against its type, a program's or a
// decoded one: it returns v, or throws. A row's items are not looked at:
// they are walk's, one by one.
function check(v, name) {
  switch (name) {
    case "none": case "bool": case "bin": case "row": return v;
    case "int":
      if (!inInt(v)) throw fail("V001", `int ${v} outside ±(2^53-1)`);
      return v;
    case "str":
      if (!validUTF16(v)) throw fail("V008", "string holds a lone surrogate");
      return v;
    case "dec":
      if (!Number.isInteger(v.scale) || v.scale < 0 || v.scale > MAX_SCALE) throw fail("V002", `decimal scale ${v.scale} outside 0 to 15`);
      if (!inInt(v.mantissa)) throw fail("V002", `decimal mantissa ${v.mantissa} outside ±(2^53-1)`);
      return v;
    case "f64":
      if (Object.is(v.value, -0)) throw fail("V003", "float -0: NaN, infinite or -0"); // which prints as 0
      if (!Number.isFinite(v.value)) throw fail("V003", `float ${v.value}: NaN, infinite or -0`);
      return v;
    case "date":
      if (!Number.isInteger(v.days) || v.days < MIN_DAY || v.days > MAX_DAY) throw fail("V004", `date ${v.days} days outside 0001-01-01 to 9999-12-31`);
      return v;
    case "utc": {
      const t = v.getTime();
      if (!(t >= MIN_DT && t <= MAX_DT)) throw fail("V005", "datetime outside 0001 to 9999");
      return v;
    }
    case "time":
      if (!Number.isInteger(v.ms) || v.ms < 0 || v.ms > MAX_TIME) throw fail("V006", `time ${v.ms} ms outside one day`);
      return v;
    case "dur":
      if (!Number.isInteger(v.ms)) throw fail("V007", "duration finer than a millisecond");
      if (!inInt(v.ms)) throw fail("V007", `duration ${v.ms} ms outside ±(2^53-1)`);
      return v;
  }
  if (typeof v === "number") throw fail("V009", `${v} is not an integer (a float is a Float)`);
  throw fail("V009", `${Object.prototype.toString.call(v)} has no ROW type`);
}

// asRow is r if it is a row, an Array: a string and a Uint8Array have a
// length and items too, and are none.
function asRow(r) {
  if (!Array.isArray(r)) throw fail("V009", `a row is an Array, not ${Object.prototype.toString.call(r)}`);
  return r;
}

// walk checks a row's items and calls f with each, its type's name and
// its path, a row before the items it holds: the one pass encode and
// format make. path is the row's, empty for the value row.
function walk(r, path, f) {
  const p = [...path, 0];
  for (let i = 0; i < r.length; i++) { // every index: a sparse array's hole is undefined, no value
    p[path.length] = i;
    const v = r[i], name = typeName(v);
    try {
      check(v, name);
      if (name === "row" && p.length === MAX_DEPTH) throw fail("R005", "rows nested deeper than four levels");
    } catch (e) { throw place(e, p, -1, 0); }
    f(v, name, p);
    if (name === "row") walk(v, p, f);
  }
}

// The bytes.

// Writer is the bytes written so far, the first n of b.
class Writer {
  constructor() { this.b = new Uint8Array(64); this.n = 0; }
  // room makes room for n bytes more and returns where they start; b may
  // be another array after it.
  room(n) {
    const at = this.n;
    this.n += n;
    if (this.n > this.b.length) {
      const b = new Uint8Array(Math.max(this.n, 2 * this.b.length));
      b.set(this.b);
      this.b = b;
    }
    return at;
  }
  byte(x) {
    const i = this.room(1);
    this.b[i] = x;
  }
  bytes(x) {
    const i = this.room(x.length);
    this.b.set(x, i);
  }
  // varint writes hi * 128 + lo, lo its last byte: a zigzag number passes
  // 2^53, its two parts do not.
  varint(hi, lo) {
    let n = 1;
    for (let h = hi; h > 0; h = Math.floor((h - 1) / 128)) n++;
    let i = this.room(n) + n - 1;
    this.b[i] = lo;
    for (; hi > 0; hi = Math.floor((hi - 1) / 128)) this.b[--i] = 0x80 | (hi - 1) % 128;
  }
  unsigned(n) { this.varint(Math.floor(n / 128), n % 128); }
  signed(n) {
    const neg = n < 0 ? 1 : 0, half = neg ? -n - 1 : n; // the number is 2 * half + neg
    this.varint(Math.floor(half / 64), (half % 64) * 2 + neg);
  }
  // head writes the tag of a value of length or count n: the short form
  // holds n in its tag, up to most; the long one counts from there.
  head(n, short, most, long) {
    if (n <= most) return this.byte(short | n);
    this.byte(long);
    this.unsigned(n - most - 1);
  }
  // str copies a short string of ASCII, as most are, itself: asking the
  // TextEncoder takes longer than all the rest of a small row.
  str(v) {
    if (v.length <= MAX_STR) {
      const at = this.room(v.length + 1);
      this.b[at] = v.length;
      let k = 0;
      for (let c; k < v.length && (c = v.charCodeAt(k)) < 0x80; k++) this.b[at + 1 + k] = c;
      if (k === v.length) return;
      this.n = at; // not ASCII: begin again
    }
    const b = te.encode(v);
    this.head(b.length, 0, MAX_STR, LSTR);
    this.bytes(b);
  }
  // item writes a checked value; of a row, its tag and count, its items
  // being values of their own.
  item(v, name) {
    switch (name) {
      case "none": this.byte(NONE); return;
      case "bool": this.byte(v ? TRUE : FALSE); return;
      case "int": this.byte(INT); this.signed(v); return;
      case "dec": this.byte(DEC | v.scale); this.signed(v.mantissa); return;
      case "f64": {
        this.byte(FLT);
        const i = this.room(8);
        new DataView(this.b.buffer).setFloat64(i, v.value, true);
        return;
      }
      case "date": this.byte(DATE); this.signed(v.days); return;
      case "utc": this.byte(DT); this.signed(v.getTime()); return;
      case "time": this.byte(TIME); this.unsigned(v.ms); return;
      case "dur": this.byte(DUR); this.signed(v.ms); return;
      case "str": this.str(v); return;
      case "bin": this.head(v.length, BYTES, MAX_BYTES, LBYTES); this.bytes(v); return;
      case "row": this.head(v.length, SROW, MAX_SROW, LROW);
    }
  }
}

// encode returns the bytes of a row (an Array), checking every value.
export function encode(row) {
  const w = new Writer();
  w.unsigned(asRow(row).length);
  walk(row, [], (v, name) => w.item(v, name));
  return w.b.slice(0, w.n);
}

// Decoder reads b from i. path and at are the item being read, and the
// offset it starts at.
class Decoder {
  constructor(b) { this.b = b; this.i = 0; this.path = []; this.at = 0; this.hi = 0; }
  // varint reads a number, hi * 128 + the byte it returns: the sum may
  // pass 2^53, inexact, but then out of every range all the same.
  varint() {
    this.hi = 0;
    for (let n = 0; ; n++) {
      if (this.i >= this.b.length) throw fail("R001", "the bytes end inside a varint");
      if (n === MAX_VARINT) throw fail("R003", "a varint longer than 8 bytes");
      const c = this.b[this.i++];
      if (c < 0x80) return c;
      this.hi = this.hi * 128 + (c & 0x7f) + 1;
    }
  }
  unsigned() {
    const lo = this.varint();
    return this.hi * 128 + lo;
  }
  signed() {
    const lo = this.varint(), half = this.hi * 64 + (lo >> 1);
    return lo & 1 ? -half - 1 : half;
  }
  // take returns the next n bytes, still b's.
  take(n) {
    if (n > this.b.length - this.i) throw fail("R001", `the bytes end inside a payload of ${n}`);
    this.i += n;
    return this.b.subarray(this.i - n, this.i);
  }
  str(n) {
    const s = this.take(n);
    try { return td.decode(s); } catch { throw fail("V008", "string not valid UTF-8"); }
  }
  bytes(n) { return new Uint8Array(this.take(n)); } // a copy, whatever kind b is
  // row reads the n items of a row; a count past the bytes left fails at
  // its first missing item.
  row(n) {
    const k = this.path.length, r = [];
    if (k === MAX_DEPTH) throw fail("R005", "rows nested deeper than four levels");
    for (let i = 0; i < n; i++) {
      this.path[k] = i;
      this.at = this.i;
      r.push(this.item());
    }
    this.path.length = k;
    return r;
  }
  item() {
    if (this.i >= this.b.length) throw fail("R001", "the bytes end before the item");
    const t = this.b[this.i++];
    if (t <= MAX_STR) return this.str(t);
    if (t < NONE) return this.bytes(t - BYTES);
    switch (t) {
      case NONE: return null;
      case FALSE: return false;
      case TRUE: return true;
      case INT: return check(this.signed(), "int");
      case FLT: {
        const s = this.take(8);
        return check(new Float(new DataView(s.buffer, s.byteOffset, 8).getFloat64(0, true)), "f64");
      }
      case DATE: return check(new Day(this.signed()), "date");
      case DT: return check(new Date(this.signed()), "utc");
      case TIME: return check(new TimeOfDay(this.unsigned()), "time");
      case DUR: return check(new Duration(this.signed()), "dur");
      case LSTR: return this.str(this.unsigned() + MAX_STR + 1);
      case LBYTES: return this.bytes(this.unsigned() + MAX_BYTES + 1);
      case LROW: return this.row(this.unsigned() + MAX_SROW + 1);
    }
    if ((t & 0xf0) === DEC) return check(new Decimal(this.signed(), t & 0x0f), "dec");
    if ((t & 0xf0) === SROW) return this.row(t & 0x0f);
    throw fail("R004", `reserved tag 0x${t.toString(16).toUpperCase()}`);
  }
}

// decode returns the row the bytes (a Uint8Array) hold; R002 if bytes
// follow it.
export function decode(bytes) {
  if (!(bytes instanceof Uint8Array)) throw new TypeError("row: decode takes a Uint8Array");
  const d = new Decoder(bytes);
  try {
    const r = d.row(d.unsigned());
    d.at = d.i;
    if (d.i < bytes.length) throw fail("R002", `${bytes.length - d.i} bytes after the row`);
    return r;
  } catch (e) { throw place(e, d.path, d.at, 0); } // d stands where it stopped
}

// The text.

// group writes s, an optional minus, digits, and perhaps a point and
// more, with an underscore between every three digits of its whole part
// when that has five or more.
function group(s) {
  const sign = s[0] === "-" ? "-" : "";
  const [whole, frac] = s.slice(sign.length).split(".");
  let out = whole;
  if (whole.length >= 5) {
    out = "";
    for (let i = 0; i < whole.length; i++) out += (i > 0 && (whole.length - i) % 3 === 0 ? "_" : "") + whole[i];
  }
  return sign + out + (frac === undefined ? "" : "." + frac);
}
function formatDecimal(v) {
  const digits = String(Math.abs(v.mantissa)).padStart(v.scale + 1, "0"), point = digits.length - v.scale;
  return group((v.mantissa < 0 ? "-" : "") + digits.slice(0, point) + (v.scale > 0 ? "." + digits.slice(point) : ""));
}
// formatFloat is JavaScript's own shortest spelling, plain from 1e-6
// up to 1e21, with the whole part grouped and an exponent's plus sign
// dropped.
function formatFloat(f) {
  const s = String(f);
  return s.includes("e") ? s.replace("e+", "e") : group(s);
}
function formatDuration(ms) {
  const sign = ms < 0 ? "-" : "";
  ms = Math.abs(ms);
  const h = Math.floor(ms / 3600000), m = Math.floor(ms / 60000) % 60, s = ms % 60000;
  return sign + (h > 0 ? `${h}h` : "") + (m > 0 ? `${m}m` : "") + (s > 0 || ms === 0 ? `${s / 1000}s` : "");
}
// quote writes a canonical string: JSON's own escapes the quote, the
// backslash and the characters below U+0020, as ROW does, and no other.
const quote = (s) => JSON.stringify(s);
const hex = (b) => Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");

// writeValue is a checked value's canonical spelling (ROW.t 6.5). A Date
// writes itself as ROW does, for every year ROW has.
function writeValue(v, name) {
  switch (name) {
    case "bool": return String(v);
    case "int": return group(String(v));
    case "dec": return formatDecimal(v);
    case "f64": return formatFloat(v.value);
    case "date": return new Date(v.days * DAY_MS).toISOString().slice(0, 10);
    case "utc": return v.toISOString();
    case "time": return new Date(v.ms).toISOString().slice(11, 23);
    case "dur": return formatDuration(v.ms);
    case "str": return quote(v);
    case "bin": return "0x" + hex(v);
  }
}

// writeItems writes a row's items, each a line that begins with label.
function writeItems(label, row) {
  let out = "";
  walk(asRow(row), [], (v, name, path) => {
    out += `${label}${path.join(".")}: ${name}${name === "none" || name === "row" ? "" : " = " + writeValue(v, name)}\n`;
  });
  return out;
}

// format returns the canonical text of a row: one line per item, each
// ended by a newline; the empty row is "".
export function format(row) { return writeItems("", row); }

// formatLabeled returns the canonical text of [{label, row}, ...], in
// their order.
export function formatLabeled(rows) {
  const seen = new Set();
  let out = "";
  for (const { label, row } of rows) {
    if (typeof label !== "string" || !validUTF16(label)) throw fail("V008", "a label that is no UTF-8 string");
    if (seen.has(label)) throw fail("T005", `label ${quote(label)} twice`);
    seen.add(label);
    out += `${quote(label)}: row\n${writeItems(quote(label) + " ", row)}`;
  }
  return out;
}

// parse returns the row of an unlabelled text, its lines in any order
// and its values in any spelling their types read.
export function parse(text) {
  const rows = read(text, false);
  return rows.length ? rows[0].row : [];
}

// parseLabeled returns [{label, row, line}, ...] of a labelled text, in
// the order its labels first appear; line is the line of the row's own
// line ("label": row), counted from 1. formatLabeled does not read it.
export function parseLabeled(text) { return read(text, true); }

// read returns the rows of a text, whose lines all begin with a label or
// none does. Sorted by row and path, as a canonical text already is, a
// row's items follow its line, so one pass over the lines builds the
// rows. A line is {num, label, row, path, value}: row is its row's place
// in the order the labels first appear, and a line of type row holds an
// empty Array, for the items on the lines after it.
function read(text, labeled) {
  const lines = [], rows = new Map();
  text.split("\n").forEach((s, n) => {
    s = trim(s.endsWith("\r") ? s.slice(0, -1) : s);
    if (s === "") return;
    const l = { num: n + 1, label: "", row: 0, path: [], value: null };
    try { parseLine(l, s, labeled); } catch (e) { throw place(e, l.path, -1, l.num); }
    if (!rows.has(l.label)) rows.set(l.label, rows.size);
    l.row = rows.get(l.label);
    lines.push(l);
  });
  lines.sort((a, b) => a.row - b.row || comparePaths(a.path, b.path)); // stable
  let i = 0; // the next line
  const at = (l, code, path, msg) => new RowError(code, path, -1, l.num, msg);
  // items reads the items of the row at path (ROW.t 6.1): the lines whose
  // paths go on from it.
  const items = (row, path) => {
    const r = [], k = path.length;
    while (i < lines.length) {
      const l = lines[i], p = l.path;
      if (l.row !== row || p.length <= k || path.some((n, j) => n !== p[j])) break;
      if (p.length > k + 1) throw at(l, "T006", p, `its row ${p.slice(0, -1).join(".")} has no line of type row`);
      if (p[k] < r.length) throw at(l, "T005", p, `position given twice (also line ${lines[i - 1].num})`);
      if (p[k] > r.length) {
        // at the line after the gap: a top-level row has no line of its own
        const missing = [...path, r.length];
        throw at(l, "T005", missing, `position ${missing.join(".")} missing`);
      }
      i++;
      r.push(Array.isArray(l.value) ? items(row, p) : l.value);
    }
    return r;
  };
  const out = [];
  while (i < lines.length) {
    const l = lines[i];
    if (labeled) {
      if (l.path.length) throw at(l, "T006", null, `row ${quote(l.label)} has no line of its own`);
      i++;
    }
    out.push({ label: l.label, row: items(l.row, []), line: l.num });
    if (i < lines.length && lines[i].row === l.row) { // its own line again: any other is an item's
      throw at(lines[i], "T005", null, `position given twice (also line ${l.num})`);
    }
  }
  return out;
}

function comparePaths(a, b) {
  for (let i = 0; i < a.length && i < b.length; i++) if (a[i] !== b[i]) return a[i] - b[i];
  return a.length - b.length;
}

const isSpace = (c) => c === " " || c === "\t";
const isDigit = (c) => c >= "0" && c <= "9";
const isHex = (c) => isDigit(c) || (c >= "a" && c <= "f") || (c >= "A" && c <= "F");
function trim(s) {
  let i = 0, j = s.length;
  while (i < j && isSpace(s[i])) i++;
  while (i < j && isSpace(s[j - 1])) j--;
  return s.slice(i, j);
}

// parseLine reads one line, trimmed and not empty, into l, its path as
// soon as that is known.
function parseLine(l, s, labeled) {
  if (!labeled && s[0] === '"') throw fail("T007", "a labelled line in an unlabelled text (parseLabeled reads labelled ones)");
  if (labeled) {
    if (s[0] !== '"') throw fail("T007", "an unlabelled line in a labelled text");
    const [label, rest, msg] = unquote(s);
    if (msg) throw fail("T001", `a broken label: ${msg}`);
    if (!validUTF16(label)) throw fail("V008", "a label not valid UTF-8");
    l.label = label;
    s = rest;
  }
  const colon = s.indexOf(":");
  if (colon < 0) throw fail("T001", "no colon");
  const path = trim(s.slice(0, colon)), item = trim(s.slice(colon + 1));
  if (path !== "" || !labeled) l.path = parsePath(path); // a labelled row's own line has none
  let end = 0;
  while (end < item.length && item[end] !== "=" && !isSpace(item[end])) end++;
  const name = item.slice(0, end), rest = trim(item.slice(end)), hasValue = rest[0] === "=";
  if (name === "") throw fail("T001", "no type name");
  if (!READERS.has(name)) throw fail("T003", `unknown type name ${JSON.stringify(name)}`);
  if (rest !== "" && !hasValue) throw fail("T001", "stray text after the type");
  if (!l.path.length && name !== "row") throw fail("T002", "a line without a path is its row's own, of type row");
  if (name === "none" && !hasValue) return;
  if (name === "row" && !hasValue) {
    if (l.path.length === MAX_DEPTH) throw fail("R005", "rows nested deeper than four levels");
    l.value = [];
    return;
  }
  l.value = parseValue(name, trim(rest.slice(1)));
}

// parsePath reads a path (ROW.t 6.1).
function parsePath(s) {
  const parts = s.split(".");
  const position = (p) => p !== "" && [...p].every(isDigit) && (p === "0" || p[0] !== "0") && inInt(Number(p));
  if (parts.length > MAX_DEPTH || !parts.every(position)) {
    throw fail("T002", `${JSON.stringify(s)} is no path: one to four positions, digits with no leading zero, a dot between`);
  }
  return parts.map(Number);
}

// READERS has every type name (ROW.t 5), and what reads its values' text
// (6.5) in any spelling that is the same value; none and row have no
// text.
const READERS = new Map([
  ["none", null], ["bool", readBool], ["int", readInt], ["dec", readDecimal], ["f64", readFloat], ["date", readDate],
  ["utc", readDatetime], ["time", readTime], ["dur", readDuration], ["str", readString], ["bin", readBytes], ["row", null],
]);

// parseValue returns the value text spells in the type named type
// (ROW.t 6.5): one value as it stands after the = of a line, with no
// spaces around it, in any spelling its type reads, never altered to
// fit. none and row have no value text (T004); an unknown type name is
// T003.
export function parseValue(type, text) {
  if (!READERS.has(type)) throw fail("T003", `unknown type name ${JSON.stringify(type)}`);
  const reader = READERS.get(type);
  if (!reader) throw fail("T004", `a ${type} has no value text`);
  if (text === "") throw fail("T004", `no value for ${type}`);
  return reader(text);
}

// formatValue returns the canonical text of one value (ROW.t 6.5),
// checking it first as encode does. none and a row have no value text
// (T004): a row's text is format's.
export function formatValue(v) {
  const name = typeName(v);
  check(v, name);
  if (name === "none" || name === "row") throw fail("T004", `a ${name} has no value text`);
  return writeValue(v, name);
}

// str is formatValue for a toString. A value outside its type has no
// canonical text, and reads as any object does.
function str(v) {
  try { return formatValue(v); } catch { return Object.prototype.toString.call(v); }
}

function readBool(s) {
  if (s !== "true" && s !== "false") throw fail("T004", `${JSON.stringify(s)} is not a bool`);
  return s === "true";
}

function readInt(s) {
  const [sign, t] = cutSign(s), [digits, rest, ok] = cutDigits(t);
  if (!ok || digits === "" || rest !== "") throw fail("T004", `${JSON.stringify(s)} is not an int`);
  const n = int53(sign, digits);
  if (!inInt(n)) throw fail("V001", `int ${s} outside ±(2^53-1)`);
  return n;
}

function readDecimal(s) {
  const [sign, t] = cutSign(s), [whole, frac, rest, ok] = cutNumber(t);
  if (!ok || rest !== "") throw fail("T004", `${JSON.stringify(s)} is not a decimal`);
  if (frac.length > MAX_SCALE) throw fail("V002", `decimal ${s}: scale ${frac.length} above 15`);
  const m = int53(sign, whole + frac);
  if (!inInt(m)) throw fail("V002", `decimal ${s}: mantissa outside ±(2^53-1)`);
  return new Decimal(m, frac.length);
}

function readFloat(s) {
  const [sign, t] = cutSign(s);
  let [whole, frac, rest, ok] = cutNumber(t), exp = "";
  if (ok && (rest[0] === "e" || rest[0] === "E")) {
    const [expSign, u] = cutSign(rest.slice(1));
    let digits;
    [digits, rest, ok] = cutDigits(u);
    ok = ok && digits !== "";
    exp = "e" + expSign + digits;
  }
  if (!ok || rest !== "") throw fail("T004", `${JSON.stringify(s)} is not a float`);
  const f = Number(`${sign}${whole || "0"}.${frac || "0"}${exp}`);
  if (!Number.isFinite(f) || Object.is(f, -0)) throw fail("V003", `float ${s} is infinite or -0`);
  return new Float(f);
}

function readDate(s) {
  const d = cutDate(s);
  if (!d || d[1] !== "") throw fail("T004", `${JSON.stringify(s)} is not a date`);
  if (d[0] < MIN_DAY || d[0] > MAX_DAY) throw fail("V004", `date ${s} outside 0001-01-01 to 9999-12-31`);
  return new Day(d[0]);
}

function readTime(s) {
  const c = cutClock(s);
  if (!c || c.rest !== "" || c.sec === 60) throw fail("T004", `${JSON.stringify(s)} is not a time`);
  if (c.fine) throw fail("V006", `time ${s} finer than a millisecond`);
  return new TimeOfDay(c.ms);
}

function readDatetime(s) {
  const bad = () => fail("T004", `${JSON.stringify(s)} is not a datetime`);
  const d = cutDate(s);
  if (!d || d[1] === "" || !"Tt ".includes(d[1][0])) throw bad();
  const c = cutClock(d[1].slice(1));
  if (!c || c.sec < 0) throw bad();
  if (c.sec === 60) throw fail("V005", `datetime ${s}: a leap second`);
  const zone = c.rest;
  let t = d[0] * DAY_MS + c.ms;
  if (zone !== "Z" && zone !== "z") {
    const h = two(zone, 1), m = two(zone, 4);
    if (zone.length !== 6 || !"+-".includes(zone[0]) || zone[3] !== ":" || h < 0 || h > 23 || m < 0 || m > 59) throw bad();
    t -= (h * 60 + m) * 60000 * (zone[0] === "-" ? -1 : 1);
  }
  if (c.fine) throw fail("V005", `datetime ${s} finer than a millisecond`);
  // in range by the instant, whatever the year written: an offset can
  // carry 0000-12-31 into 0001
  if (t < MIN_DT || t > MAX_DT) throw fail("V005", `datetime ${s} outside 0001 to 9999`);
  return new Date(t);
}

// readDuration reads parts h, m, s and ms, in that order, each once, each
// a number, whose fraction must come to whole milliseconds.
function readDuration(s) {
  const units = [["h", 3600000], ["m", 60000], ["s", 1000], ["ms", 1]];
  const negative = s[0] === "-";
  let t = negative ? s.slice(1) : s, total = 0, fine = false;
  do {
    const [whole, frac, rest, ok] = cutNumber(t);
    let n = 0;
    while (n < rest.length && "hms".includes(rest[n])) n++;
    while (units.length && units[0][0] !== rest.slice(0, n)) units.shift();
    if (!ok || !units.length) throw fail("T004", `${JSON.stringify(s)} is not a duration`);
    const ms = units.shift()[1];
    total += Math.min(Number(whole), Math.floor(MAX_INT / ms) + 1) * ms; // past MAX_INT when whole is, and no further
    // An hour is 2^7 x 3^2 x 5^5 ms: seven digits hold any fraction of it
    // that is whole milliseconds, and so any of the other units.
    const seven = Number(frac.slice(0, 7).padEnd(7, "0")) * ms;
    total += Math.floor(seven / 1e7);
    fine = fine || seven % 1e7 !== 0 || [...frac.slice(7)].some((x) => x !== "0");
    t = rest.slice(n);
  } while (t !== "");
  if (fine) throw fail("V007", `duration ${s} finer than a millisecond`);
  if (!inInt(total)) throw fail("V007", `duration ${s} outside ±(2^53-1) ms`);
  return new Duration(negative && total ? -total : total);
}

function readString(s) {
  const [v, rest, msg] = unquote(s);
  if (msg) throw fail("T004", msg);
  if (rest !== "") throw fail("T004", "text after the string");
  if (!validUTF16(v)) throw fail("V008", "string not valid UTF-8");
  return v;
}

function readBytes(s) {
  if (!s.startsWith("0x") && !s.startsWith("0X")) throw fail("T004", `${JSON.stringify(s)} does not start 0x`);
  const h = s.slice(2);
  if (h.length % 2 || ![...h].every(isHex)) throw fail("T004", `${JSON.stringify(s)} is not two hex digits a byte`);
  return new Uint8Array(h.length / 2).map((_, i) => parseInt(h.slice(2 * i, 2 * i + 2), 16));
}

// int53 is the integer of a sign, "-" or "", and digits: past 2^53-1 it is
// inexact, but no safe integer all the same. Never -0.
function int53(sign, digits) {
  const n = Number(digits);
  return sign && n ? -n : n;
}

// The cut functions read something off the front of s and return it with
// what follows.

function cutSign(s) {
  return s[0] === "-" || s[0] === "+" ? [s[0] === "-" ? "-" : "", s.slice(1)] : ["", s];
}

// cutDigits cuts a run of digits, perhaps none, without the underscores
// in it: [digits, rest, ok], ok false if one does not stand alone between
// two digits.
function cutDigits(s) {
  let i = 0;
  while (isDigit(s[i]) || s[i] === "_") i++;
  const run = s.slice(0, i);
  return [run.split("_").join(""), s.slice(i), !(run.startsWith("_") || run.endsWith("_") || run.includes("__"))];
}

// cutNumber cuts digits, a point and digits, one run at least: [whole,
// frac, rest, ok].
function cutNumber(s) {
  let [whole, rest, ok] = cutDigits(s), frac = "";
  if (ok && rest[0] === ".") [frac, rest, ok] = cutDigits(rest.slice(1));
  return [whole, frac, rest, ok && whole + frac !== ""];
}

// cutDate cuts YYYY-MM-DD, a year of four digits, or more with no zero
// first: [day, rest], or null. A year past 99999 is far enough beyond a
// date's range to stand as 100000.
function cutDate(s) {
  const k = s.indexOf("-"), m = two(s, k + 1), d = two(s, k + 4);
  if (k < 4 || ![...s.slice(0, k)].every(isDigit) || (k > 4 && s[0] === "0") || s[k + 3] !== "-") return null;
  // 400 years, 146097 days, on: Date.UTC takes the years 0 to 99 for 19xx
  const t = new Date(Date.UTC(Math.min(Number(s.slice(0, k)), 100000) + 400, m - 1, d));
  // a day or month there is none of comes back as another
  if (t.getUTCMonth() !== m - 1 || t.getUTCDate() !== d) return null;
  return [t.getTime() / DAY_MS - 146097, s.slice(k + 6)];
}

// cutClock cuts HH:MM[:SS[.fff...]], up to the leap second 23:59:60: its
// milliseconds, its seconds or -1 if it has none, whether it is finer
// than a millisecond, and the rest; or null.
function cutClock(s) {
  const h = two(s, 0), m = two(s, 3);
  if (h < 0 || h > 23 || m < 0 || m > 59 || s[2] !== ":") return null;
  const c = { ms: (h * 60 + m) * 60000, sec: -1, fine: false, rest: s.slice(5) };
  if (c.rest[0] !== ":") return c;
  c.sec = two(c.rest, 1);
  if (c.sec < 0 || c.sec > 60) return null;
  c.ms += c.sec * 1000;
  c.rest = c.rest.slice(3);
  if (c.rest[0] !== ".") return c;
  let n = 1;
  while (isDigit(c.rest[n])) n++;
  const f = c.rest.slice(1, n);
  if (f === "") return null;
  c.ms += Number(f.slice(0, 3).padEnd(3, "0"));
  c.fine = [...f.slice(3)].some((x) => x !== "0");
  c.rest = c.rest.slice(n);
  return c;
}

// two is the two digits at s[i], or -1.
function two(s, i) { return isDigit(s[i]) && isDigit(s[i + 1]) ? Number(s[i] + s[i + 1]) : -1; }

// The one-letter escapes and what each stands for.
const ESCAPES = '"\\/bfnrt', ESCAPED = '"\\/\b\f\n\r\t';

// unquote cuts a JSON string: [value, rest, ""], or, third, what is wrong
// with it. A surrogate escaped alone comes out alone.
function unquote(s) {
  if (s[0] !== '"') return ["", "", "no opening quote"];
  let out = "", i = 1;
  for (;;) {
    let j = i;
    for (let c; (c = s.charCodeAt(j)) >= 0x20 && c !== 0x22 && c !== 0x5c;) j++;
    out += s.slice(i, j);
    if (j >= s.length) return ["", "", "no closing quote"];
    if (s[j] === '"') return [out, s.slice(j + 1), ""];
    if (s[j] !== "\\") return ["", "", "a raw control character in a string"];
    if (j + 1 >= s.length) return ["", "", "a string ends in a backslash"];
    const e = s[j + 1], k = ESCAPES.indexOf(e);
    i = j + 2;
    if (k >= 0) { out += ESCAPED[k]; continue; }
    if (e !== "u") return ["", "", `an unknown escape \\${String.fromCodePoint(s.codePointAt(j + 1))}`];
    const h = s.slice(i, i + 4);
    if (h.length < 4 || ![...h].every(isHex)) return ["", "", "a broken \\u escape"];
    out += String.fromCharCode(parseInt(h, 16));
    i += 4;
  }
}
