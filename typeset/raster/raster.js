// raster.js reads a raster (RASTER.t) in a browser, and gives it as HTML. It
// is an ES module with no imports. read.go is its twin: testdata/vectors.json
// holds them to the same results.

// The characters of the format, each run its first and its last.
const LIST = `0020-007E 00A1-00AC 00AE-017F 0192 01FC-01FF 0218-021B 02C6-02C7
02D8-02D9 02DB-02DD 0384-0386 0388-038A 038C 038E-03A1 03A3-03CE
0401-040C 040E-044F 0451-045C 045E-045F 0490-0491 2013-2014 2018-201E
2020-2022 2026 2030 2032-2033 2039-203A 203C 203E 20AC 2116 2122
2190-2195 2206 2212 2215 2219-221A 221E 2229 2248 2260-2261 2264-2265
2302 2500 2502 250C 2510 2514 2518 251C 2524 252C 2534 253C 2550-256C
2580 2584 2588 258C 2590-2593 25A0 25B2 25BA 25BC 25C4 25CA-25CB 25CF`;
const CHARS = new Set(LIST.split(/\s+/).flatMap((run) => {
  const [first, last = first] = run.split("-").map((x) => parseInt(x, 16));
  return Array.from({ length: last - first + 1 }, (_, i) => first + i);
}));

const RULE = 5, ITALIAN = 3;

// Reader holds a board and applies inputs to it. board is null until a header
// comes, and then {width, language, asOf, validFor, rows}, each row {role,
// segments}, each segment {text, fg, ground, bold, target}, target "" for
// none. The rows are as they were sent, not cut to the width: see shown.
// What is not in the format is read as it says: a role or a language as 0, a
// character as □, and a rule's segments not at all.
export class Reader {
  board = null;

  // read applies an input, a Uint8Array. If it is malformed it throws, and
  // nothing of it is applied. A board it gave before does not change.
  read(input) {
    const d = new Decoder(input);
    let board = this.board && { ...this.board, rows: this.board.rows.slice() };
    while (d.at < input.length) {
      const number = d.byte();
      if (number === 0) {
        const { height, ...h } = d.header();
        h.rows = board ? board.rows.slice(0, height) : [];
        while (h.rows.length < height) h.rows.push({ role: 0, segments: [] });
        board = h;
        continue;
      }
      const row = d.row();
      if (board && number <= board.rows.length) board.rows[number - 1] = row;
    }
    this.board = board;
  }
}

class Decoder {
  constructor(b) { this.b = b; this.at = 0; }

  fail(why, at = this.at) { throw new Error(`raster: byte ${at}: ${why}`); }

  // skip moves past n bytes, and gives where they begin.
  skip(n) {
    if (this.at + n > this.b.length) this.fail("the input ends inside a record", this.b.length);
    this.at += n;
    return this.at - n;
  }

  byte() { return this.b[this.skip(1)]; }

  header() {
    const len = this.byte();
    if (len < 9) this.fail(`a header of ${len} bytes, under 9`, this.at - 1);
    const h = this.skip(len), v = new DataView(this.b.buffer, this.b.byteOffset + h, 9);
    return {
      height: v.getUint8(0), width: v.getUint8(1), language: v.getUint8(2) > ITALIAN ? 0 : v.getUint8(2),
      asOf: v.getUint32(3, true), validFor: v.getUint16(7, true),
    };
  }

  row() {
    let role = this.byte(), columns = 0;
    if (role > RULE) role = 0;
    const segments = [];
    for (;;) {
      const at = this.at, n = this.byte();
      if (n === 0) return { role, segments: role === RULE ? [] : segments };
      if ((columns += n) > 255) this.fail("a row of more than 255 columns", at);
      const style = this.byte(), target = style & 0x80 ? this.target() : "";
      segments.push({ text: this.text(n), fg: style & 7, ground: style >> 3 & 7, bold: (style & 0x40) !== 0, target });
    }
  }

  target() {
    const n = this.byte();
    if (n === 0) this.fail("a link with no target", this.at - 1);
    const t = this.b.subarray(this.skip(n), this.at);
    const bad = t.findIndex((c) => c < 0x21 || c > 0x7e);
    if (bad >= 0) this.fail("a target with a byte that is not 21 to 7E", this.at - n + bad);
    return String.fromCharCode(...t);
  }

  // text reads n code points.
  text(n) {
    let out = "";
    for (; n > 0; n--) {
      const at = this.at, c = this.byte();
      const more = c < 0x80 ? 0 : c >= 0xc2 && c <= 0xdf ? 1 : c >= 0xe0 && c <= 0xef ? 2 : c >= 0xf0 && c <= 0xf4 ? 3 : -1;
      if (more < 0) this.fail("text that is not UTF-8", at);
      let p = more === 0 ? c : c & (0x3f >> more);
      for (let i = 0; i < more; i++) {
        const x = this.byte();
        if ((x & 0xc0) !== 0x80) this.fail("text that is not UTF-8", at);
        p = p << 6 | x & 0x3f;
      }
      if (more === 2 && (p < 0x800 || p >= 0xd800 && p <= 0xdfff) || more === 3 && (p < 0x10000 || p > 0x10ffff)) {
        this.fail("text that is not UTF-8", at);
      }
      out += CHARS.has(p) ? String.fromCodePoint(p) : "□";
    }
    return out;
  }
}

// shown is the segments of a row that fill the board's width and no more:
// clipped at it, or with spaces after them on the last one's ground.
export function shown(board, row) {
  const out = [];
  let left = board.width, ground = 0;
  for (const s of row.segments) {
    if (left === 0) break;
    const text = s.text.slice(0, left); // no character of the format takes two units
    out.push({ ...s, text });
    left -= text.length;
    ground = s.ground;
  }
  if (left > 0) out.push({ text: " ".repeat(left), fg: 0, ground, bold: false, target: "" });
  return out;
}

const esc = (s) => s.replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`);
// A letter or a mark nearly every fixed-width font has; any other is put in a
// box of its own, one column wide, in case it comes from another font.
const ODD = /[^\u0020-\u007e\u00a1-\u00ff\u0384-\u03ce\u2013\u2014\u2018-\u201e\u2022\u2026\u20ac]/g;
const words = (s) => esc(s).replace(ODD, "<i>$&</i>");

const TAG = ["div", "h2", "h3", "div", "div"], ROLE = ["", " title", " heading", " labels", " footer"];
const LANG = ["", ' lang="en"', ' lang="el"', ' lang="it"'];

// html is a board as HTML: a div.board, and in it a div.row for each row, or
// an h2.title, an h3.heading, a div.labels or a div.footer, and an hr for a
// rule. What differs from the theme's own text is in a span of the classes f1
// to f7, its colour, g1 to g7, its ground, and b, if it is bold. A link is an
// a with the same classes, and in it a u of its words without the spaces
// round them, which are a part of it all the same and can be tapped. The page
// gives those their looks, and a column its width: 1ch, in a fixed-width font,
// with spaces kept. --w is the board's width.
//
// href says where a target goes, as the page means it, or gives "" for one
// that it will not follow, which is then text.
export function html(board, href) {
  const rows = board.rows.map((r) => {
    if (r.role === RULE) return "<hr>";
    const cells = shown(board, r).map((s) => {
      const cls = [s.fg && `f${s.fg}`, s.ground && `g${s.ground}`, s.bold && "b"].filter(Boolean).join(" ");
      const to = s.target && href(s.target), mark = cls && ` class="${cls}"`;
      if (to) {
        const [, before, what, after] = /^( *)(.*?)( *)$/.exec(s.text);
        return `<a${mark} href="${esc(to)}">${before}<u>${words(what)}</u>${after}</a>`;
      }
      return cls ? `<span${mark}>${words(s.text)}</span>` : words(s.text);
    }).join("");
    return `<${TAG[r.role]} class="row${ROLE[r.role]}">${cells}</${TAG[r.role]}>`;
  });
  return `<div class="board" style="--w:${board.width}"${LANG[board.language]}>${rows.join("")}</div>`;
}
