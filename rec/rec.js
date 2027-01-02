// rec.js: REC, the records dialect (REC.t), in JavaScript: the twin of the
// Go package repani.com/rec, file for file (rec.go, lint.go, codec.go,
// check.go), with the same errors word for word. js_test.go runs it in
// headless Chrome against what the Go side gives for the same cases.
//
// A record is {type, fields}: fields by name, each what row.js decodes
// (string, number, boolean, Decimal, Day, ...), except that a nested row or
// record is a record (type "" for a row), a repeated one an Array, and an
// absent one null.
//
// A state is the stream as it stands: get(type, k) the stored record of type
// whose key field is k (k null for a type with one key and no field), or
// null; each(type, f) calls f with each stored record until f returns false.

import * as row from "/row.js";
import * as dec from "/dec.js";

class Fail extends Error {}
const fail = (msg) => new Fail(msg);

const BASES = new Set(["str", "int", "dec", "f64", "bool", "date", "utc", "time", "dur", "bin"]);
const CMP = {
  ">": (r) => r > 0, ">=": (r) => r >= 0, "<": (r) => r < 0, "<=": (r) => r <= 0,
  "!=": (r) => r !== 0, "==": (r) => r === 0,
};
const FUNCS = new Set(["sum", "any", "all", "len", "distinct", "unique"]);
const fields = () => Object.create(null);
const te = new TextEncoder();
const quote = (s) => row.formatValue(s); // a string as ROW's text writes it

// ------------------------------------------------------------------ lexing

const LIT = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz._:+-";
const NUM = "0123456789.";

// lex reads a statement's tokens; lexExpr a check's, where / divides and
// starts no pattern, and a sign is the parser's.
// open(i, msg, hint) tells of a string or a pattern its line does not close.
const lex = (src, open) => lexer(src, true, open);
const lexExpr = (src, open) => lexer(src, false, open);

function lexer(src, patterns, open) {
  const out = [];
  let keys = false;
  const sp = (c) => c === " " || c === "\t" || c === "\n" || c === "\r";
  // after: a space came before the token; a type's arguments, money(cur), have none
  let spaced = false;
  const push = (t) => { t.after = spaced; spaced = false; t.i = from; out.push(t); };
  let from = 0;
  for (let i = 0; i < src.length;) {
    const c = src[i];
    if (out.length) out[out.length - 1].end ??= i;
    from = i;
    if (sp(c)) { i++; spaced = true; continue; }
    if (keys) {
      let j = i;
      while (j < src.length && !sp(src[j])) j++;
      const w = src.slice(i, j);
      i = j;
      if (w === "once" || w === "rows") { keys = false; push({ k: "n", s: w }); }
      else if (w === "|") push({ k: "o", s: w });
      else push({ k: "k", s: w });
      continue;
    }
    if (c === '"' || c === "/" && patterns) {
      let j = i + 1;
      while (j < src.length && src[j] !== c && src[j] !== "\n") { if (src[j] === "\\") j++; j++; }
      if (j >= src.length || src[j] !== c) {
        const w = /^.[^ \t\n)\]]*/.exec(src.slice(i))[0];
        open(i, `the ${c === "/" ? "pattern" : "string"} ${w} has no closing ${c}`, "write " + (c === "/" ? "/" + unanchored(w.slice(1))[0] : w) + c);
      }
      push(c === '"' ? { k: "s", s: src.slice(i, j + 1) } : { k: "p", s: src.slice(i + 1, j) });
      i = j + 1;
      continue;
    }
    if (c >= "a" && c <= "z" || c === "_") {
      let j = i;
      while (j < src.length && (src[j] >= "a" && src[j] <= "z" || src[j] >= "0" && src[j] <= "9" || src[j] === "_")) j++;
      push({ k: "n", s: src.slice(i, j) });
      keys = src.slice(i, j) === "at";
      i = j;
      continue;
    }
    if (c >= "0" && c <= "9" || patterns && (c === "-" || c === "+" || c >= "A" && c <= "Z")) {
      // a sign starts a literal in a statement (> -5); in a check it is the
      // parser's, and a literal is a number: 2-1 is a subtraction
      const chars = patterns ? LIT : NUM;
      let j = i + 1;
      while (j < src.length && chars.includes(src[j])) j++;
      push({ k: "l", s: src.slice(i, j) });
      i = j;
      continue;
    }
    const two = src.slice(i, i + 2);
    if (two === ">=" || two === "<=" || two === "!=" || two === "==") { push({ k: "o", s: two }); i += 2; continue; }
    const ch = String.fromCodePoint(src.codePointAt(i));
    push({ k: "o", s: ch });
    i += ch.length;
  }
  if (out.length) out[out.length - 1].end ??= src.length;
  out.push({ k: "", s: "", after: true, i: src.length, end: src.length });
  return out;
}

// stripComment drops a # comment: a # at the line's start or after a space,
// followed by a space or the end, outside a string.
function stripComment(l) {
  let inq = "";
  for (let i = 0; i < l.length; i++) {
    const c = l[i];
    if (inq && c === "\\") i++;
    else if (c === inq) inq = "";
    else if (!inq && c === '"') inq = c;
    else if (!inq && c === "#" && (i === 0 || l[i - 1] === " ") && (i + 1 === l.length || l[i + 1] === " ")) {
      return l.slice(0, i).replace(/[ \t]+$/, "");
    }
  }
  return l;
}

// ------------------------------------------------------------------ parsing

const isTok = (t, s) => (t.k === "o" || t.k === "n") && t.s === s;
const bareCmp = (t) => t.k === "o" && !!CMP[t.s] && t.s !== "==";
const WHOLE_NAME = /^[a-z_][a-z0-9_]*$/;
const headName = (src) => /^[a-z_][a-z0-9_]*/.exec(src)?.[0] ?? "";
const lastPart = (at) => at.slice(at.lastIndexOf(".") + 1);

// A Parser reads one source: lines is the file:line of each of its lines, at
// what it reads, for errors (a record's name, a.b its field), known every
// statement's name and its file:line, errs where a note goes.
class Parser {
  constructor(src, lines, at, known, errs, lexes) {
    Object.assign(this, { src, lines, at, known, errs, i: 0, last: 0, list: false });
    this.t = lexes(src, (i, msg, hint) => { throw fail(this.said(i, msg, hint)); });
  }
  peek() { return this.t[this.i]; }
  // next is the next token; the last, the end, is never passed.
  next() { const t = this.t[this.i]; if (t.k !== "") this.i++; return t; }
  is(s) { return isTok(this.peek(), s); }
  // ahead is the token n past the next one.
  ahead(n) { return this.t[Math.min(this.i + n, this.t.length - 1)]; }

  // where is the file:line of a place in the source.
  where(i) {
    const before = this.src.slice(0, i);
    return this.lines[(i < this.src.length ? before : before.replace(/[ \t\n]+$/, "")).split("\n").length - 1];
  }

  // said is a message as it is told: its place, what is wrong, then what to
  // write instead.
  said(i, msg, hint) {
    return `${this.where(i)}: ${this.at && this.at + ": "}${msg}${hint && "; " + hint}`;
  }

  // fail ends the statement's reading; note tells an error and reads on.
  fail(msg, hint = "") {
    const t = this.peek();
    throw fail(this.said(t.i, `${msg}, at ${t.k === "" ? "the end" : quote(t.s)}`, swallowed(this) || hint));
  }
  note(i, msg, hint) { this.errs.push(this.said(i, msg, hint)); }

  expect(s, hint) { if (!this.is(s)) this.fail("want " + s, hint); this.i++; }
  name(want, hint) {
    const t = this.peek();
    if (t.k !== "n") this.fail("want " + want, hint);
    this.i++;
    return t.s;
  }
  hasEquals() { return this.t.some((t) => t.k === "o" && t.s === "="); }

  // text is the source from token i to before token j, spacing aside.
  text(i, j) { return j <= i ? "" : words(this.src.slice(this.t[i].i, this.t[j - 1].end)).join(" "); }

  // key reads a key template, the next token.
  key() {
    const { s } = this.peek();
    const i = s.indexOf("{"), j = s.indexOf("}");
    if (i < 0) { this.next(); return { prefix: s, hole: "", typ: null }; }
    if (j < 0) this.fail("a key has at most one hole, at its end, and this one is not closed", `write ${s}}; a key holds no space`);
    if (s.split("{").length !== 2) this.fail("a key has at most one hole, at its end", `write ${s.slice(0, j + 1)}; a record of two parts has one field that names it`);
    if (j !== s.length - 1) this.fail("a key has at most one hole, at its end", "write " + s.slice(0, j + 1));
    const k = { prefix: s.slice(0, i), hole: s.slice(i + 1, -1), typ: null };
    const c = k.hole.indexOf(":");
    if (c >= 0) {
      const t = k.hole.slice(c + 1);
      k.hole = k.hole.slice(0, c);
      const q = new Parser(t, [this.where(this.peek().i)], `${this.at} key ${k.hole}`, this.known, this.errs, lex);
      k.typ = q.typ();
      if (q.peek().k !== "") q.fail("trailing", `a hole's type is a name, as {${k.hole}:str}`);
    }
    if (!WHOLE_NAME.test(k.hole)) this.fail("want a field's name in the key's hole", "as " + keyLike(this));
    this.next();
    return k;
  }

  // fields reads fields up to what ends them: "at", or a bracket; "|" and
  // ")" both end an alternative's.
  fields(end) {
    const ps = [];
    while (!this.is(end) && !(end === ")" && this.is("|"))) {
      const t = this.peek();
      if (end === "at" && t.k === "") this.fail("no at and key after the fields", "end it with its key, as " + keyLike(this));
      if (end !== "at" && (t.k === "" || isTok(t, "at") && this.ahead(1).k === "k")) this.fail("want " + end, "a bracket is not closed");
      ps.push(this.field());
    }
    if (!ps.length && end !== "at") {
      this.fail("want a field", { "]": `a list names its items: write [${item(this)}:str]`, "}": "a row names its items, as {x:str y:int}" }[end] ?? "");
    }
    return ps;
  }

  field() {
    const t = this.peek();
    const where = this.where(t.i);
    if (this.is("(")) {
      const args = apart(this);
      if (args) this.fail("a type's arguments touch its name", "write " + args);
      this.next();
      const g = { name: "", where, typ: null, alts: [] };
      for (;;) {
        if (this.is("none")) { this.next(); g.alts.push(noneAlt()); }
        else g.alts.push(this.fields(")"));
        if (this.is(")")) { this.next(); break; }
        this.expect("|", "");
      }
      if (this.is("?")) { this.next(); g.alts.push(noneAlt()); }
      return g;
    }
    if (t.k !== "n" || ruleAhead(this)) this.fail("want a field", strayHint(this));
    this.last = this.i;
    this.next();
    const f = { name: t.s, where, typ: null, alts: null };
    const over = this.at;
    this.at = over ? `${over}.${f.name}` : f.name;
    const nt = this.peek();
    if (!nt.after && (nt.k === "l" || isTok(nt, ".") || isTok(nt, "-"))) {
      this.at = over;
      this.i--;
      this.fail("want a field", misnamed(wordAt(this, t.i)));
    }
    if (this.is(":")) { this.next(); f.typ = this.typ(); }
    else { bare(this, over, t); f.typ = named(f.name); }
    this.at = over;
    if (this.is("?")) { this.next(); return { name: "", where, typ: null, alts: [[f], noneAlt()] }; }
    return f;
  }

  typ() {
    let t;
    const { list, i: start } = this;
    if (this.is("{")) {
      this.next();
      this.list = false;
      t = newTyp({ row: this.fields("}") });
      this.next();
    } else if (this.is("[")) {
      this.next();
      this.list = true;
      t = newTyp({ list: this.fields("]") });
      this.next();
    } else if (this.is("(")) {
      this.next();
      t = newTyp({ union: [] });
      for (;;) {
        t.union.push(this.typ());
        if (this.is(")")) { this.next(); break; }
        this.expect("|", "a union of record types is (x | y)");
      }
    } else {
      const tk = this.peek();
      if (tk.k !== "n") this.fail("want a type", typeHint(this));
      untyped(this, tk);
      this.next();
      t = named(tk.s);
      if (t.ref && this.is("(") && !this.peek().after) { // money(cur); "person (" is a group after it
        this.next();
        while (!this.is(")")) {
          t.args.push(this.name("a field's name or )", "a type's arguments are fields before it, as money(cur)"));
          if (this.is(",")) this.next();
        }
        this.next();
      }
    }
    this.list = list;
    for (;;) {
      const tk = this.peek();
      if (t.list && ruleAhead(this) && !this.is("len")) this.fail("a rule on a list's items", insideHint(this, start));
      if (tk.k === "p") {
        t.cons.push({ pat: this.pattern(tk.s), src: tk.s });
        this.next();
      } else if (bareCmp(tk)) {
        this.next();
        t.cons.push({ op: tk.s, lit: this.lit(tk.s) });
      } else if (this.is("len") || this.is("bytes")) {
        const w = this.next().s;
        const op = this.peek();
        if (!bareCmp(op) || op.s === "!=") this.fail(`${w} takes >, >=, < or <=`, `as ${w} <= 10`);
        this.next();
        t.cons.push({ count: true, bytes: w === "bytes", op: op.s, lit: this.lit(op.s) });
      } else if (this.is("scale")) {
        this.next();
        const c = { isScale: true, scale: "", table: "", key: "", field: "" };
        if (this.peek().k === "l") c.scale = this.next().s;
        else {
          const as = "a scale is a number, as dec scale 2, or looked up, as scale iso[cur].digits";
          c.table = this.name("a scale", as);
          this.expect("[", as);
          c.key = this.name("a field's name", as);
          this.expect("]", as);
          this.expect(".", as);
          c.field = this.name("a field's name", as);
        }
        t.cons.push(c);
      } else if (this.is("in")) {
        this.next();
        t.cons.push(this.domain());
      } else {
        if (this.is("[") && !tk.after) this.fail("trailing", `a list is written [${item(this)}:${this.text(start, this.i)}]`);
        return t;
      }
    }
  }

  // lit is the value a comparison takes.
  lit(op) {
    const t = this.peek();
    if (t.k !== "l" && t.k !== "s" && !isTok(t, "true") && !isTok(t, "false")) this.fail("want a value after " + op, litHint(this, op));
    return this.next().s;
  }

  // domain reads what follows in: an elem, a reference (a name: T or T.f)
  // or a literal, or several in parentheses.
  domain() {
    const c = { isIn: true, elems: [] };
    const start = this.i;
    const many = this.is("(");
    if (many) this.next();
    let said = false;
    while (!many || !this.is(")")) {
      const t = this.peek();
      const ends = t.k === "" || isTok(t, "at") && this.ahead(1).k === "k";
      if (ends && many) this.fail("want a value or )", "the ( is not closed: write in " + choice(this, start));
      if (ends || t.k !== "n" && t.k !== "l" && t.k !== "s") {
        this.fail("want a reference or a literal", "the values stand in parentheses, parted by spaces, a str's in double quotes: write in " + choice(this, start));
      }
      this.next();
      if (t.k !== "n") c.elems.push({ table: "", field: "", lit: t.s });
      else {
        if (this.is("[")) this.fail(`a domain is every record's value: ${t.s} or ${t.s}.f; ${t.s}[k] is one record, in a check`);
        const e = { table: t.s, field: "", lit: "" };
        if (this.is(".")) { this.next(); e.field = this.name("a field's name", ""); }
        c.elems.push(e);
        if (!this.known.has(t.s) && !said) {
          said = true;
          if (!many) { // the words that go on with it
            while (this.peek().k === "n" && this.ahead(1).s !== ":" && this.ahead(1).k !== "k" && !this.known.has(this.peek().s) && !ruleAhead(this)) this.next();
          }
          this.note(t.i, `in ${t.s}, which is no record type`, domainHint(this, t.s, start));
        }
      }
      if (!many) {
        const { k } = this.peek();
        if (t.k !== "n" && (k === "l" || k === "s")) this.fail("trailing", "several values stand in parentheses: write in " + choice(this, start));
        return c;
      }
    }
    if (!c.elems.length) this.fail("want a value", 'in lists the values allowed, as in ("a" "b")');
    this.next();
    return c;
  }

  pattern(s) {
    const b = bracketed(this.peek());
    if (b !== null) this.fail("the pattern holds the list's ]", `its closing / goes before the ]: write /${b}/]`);
    for (const bad of ["(?=", "(?!", "(?<", "\\p", "\\P", "\\b", "\\B", "\\s", "\\S", "[[:", "\\x{"]) {
      if (s.includes(bad)) this.fail(`pattern /${s}/ uses ${bad}, which Go and JavaScript read apart`);
    }
    if (/\\u(?:[^{]|$)/.test(s)) this.fail(`pattern /${s}/ uses \\u without braces, which Go and JavaScript read apart`);
    const q = s.indexOf("(?");
    if (q >= 0 && !s.startsWith("(?:", q)) this.fail(`pattern /${s}/ uses (?, which Go and JavaScript read apart`);
    if (/\\[1-9]/.test(s)) this.fail(`pattern /${s}/ has a backreference`);
    if (anchors(s)) this.note(this.peek().i, `the pattern /${s}/ ${anchors(s)}, and a pattern matches the whole value`, wholeHint(s));
    try { return new RegExp("^(?:" + s + ")$", "su"); } catch (e) { this.fail(`pattern /${s}/: ${e.message}`); }
  }
}

const noneAlt = () => [{ name: "", typ: null, alts: null }];
const newTyp = (o) => ({ base: "", ref: "", args: [], row: null, list: null, union: null, cons: [], ...o });
const named = (n) => (BASES.has(n) ? newTyp({ base: n }) : newTyp({ ref: n }));

// ------------------------------------------------------------------ hints

// What to write instead: the second half of an error's message, as hint.go
// gives it. Whoever wrote the file, most often an agent, corrects it from
// the message alone.

const TYPES = "str int dec f64 bool date utc time dur bin";

// how a value of each base type is written
const FORM = {
  int: "an int is written 12", dec: "a dec is written 12.50", f64: "an f64 is written 12.5", bool: "a bool is true or false",
  date: "a date is written 2027-01-31", utc: "a utc is written 2027-01-31T06:30:00Z", time: "a time is written 06:30",
  dur: "a dur is written 1h30m", bin: "a bin is written 0x0aff",
};

// what the types are called elsewhere
const OTHER_NAMES = new Map(Object.entries({
  str: "string text varchar char url uri email uuid", int: "integer number long i64 int64 uint", bool: "boolean",
  dec: "decimal numeric money currency", f64: "float double real float64", utc: "datetime timestamp instant", date: "day",
  dur: "duration interval", bin: "bytes binary blob",
}).flatMap(([t, ns]) => ns.split(" ").map((n) => [n, t])));

const words = (s) => s.split(/\s+/).filter(Boolean);

// misread is why s is no value of a base type, e being ROW's answer.
function misread(base, s, e) {
  if (!e.code) return e.message;
  return e.code === "T004" && FORM[base] ? `${s} is not ${article(base)}; ${FORM[base]}` : e.msg;
}

// near is the one of names that w seems to mean, or "".
function near(w, names) {
  let best = "", least = 0;
  const a = [...w.toLowerCase()];
  const most = a.length === 3 ? 1 : a.length > 3 ? Math.max(1, Math.floor(a.length / 3)) : 0;
  for (const n of names) {
    const b = [...n.toLowerCase()];
    if (a.join("") === b.join("")) return n;
    const d = distance(a, b);
    if (d <= most && (!best || d < least)) { best = n; least = d; }
  }
  return best;
}

// distance is how many letters part a from b.
function distance(a, b) {
  let was = [0, ...b.keys()].map((_, j) => j);
  a.forEach((x, i) => {
    const now = [i + 1];
    b.forEach((y, j) => now.push(Math.min(was[j] + (x === y ? 0 : 1), was[j + 1] + 1, now[j] + 1)));
    was = now;
  });
  return was[b.length];
}

// misnamed is the hint for a word that is no name: how to spell it.
function misnamed(word) {
  const w = word.replace(/[,;.]+$/, "");
  const n = w.replace(/([a-z0-9])([A-Z])/g, "$1_$2").replace(/[^A-Za-z0-9]+/g, "_").toLowerCase().replace(/^_+|_+$/g, "");
  if (!/^[a-z]/.test(n)) return "a name is lowercase letters, digits and _, a letter first";
  return `a name is lowercase letters, digits and _: write ${n}, not ${w}`;
}

// wordAt is the source's word from i, up to a space or punctuation.
const wordAt = (p, i) => /^[^ \t\n\r:?()[\]{}|="]*/.exec(p.src.slice(i))[0];

// ruleAhead: the next token starts a rule, not a field of that name.
function ruleAhead(p) {
  const t = p.peek(), n = p.ahead(1);
  if (t.k === "p") return t.s !== "";
  if (t.k === "o") return bareCmp(t);
  if (t.k !== "n" || p.known.has(t.s) || n.s === ":" && n.k === "o") return false;
  return t.s === "in" || (t.s === "len" || t.s === "bytes") && n.k === "o" && !!CMP[n.s] || t.s === "scale" && (n.k === "l" || n.k === "n");
}

// rule is the text of the rule that starts at the next token.
function rule(p) {
  const t = p.peek(), v = p.ahead(1);
  let n = 2;
  if (t.k === "p") return `/${unanchored(t.s)[0]}/`;
  else if (t.s === "len" || t.s === "bytes") n = 3;
  else if (t.s === "in" && (v.k !== "n" || !p.known.has(v.s))) return "in " + choice(p, p.i + 1);
  return p.text(p.i, Math.min(p.i + n, p.t.length - 1));
}

// choice is the values from token i on, as in takes them: in parentheses,
// parted by spaces, a word quoted.
function choice(p, i) {
  const vs = [];
  let deep = 0;
  for (; i < p.t.length; i++) {
    const t = p.t[i], n = p.t[i + 1];
    if (t.k === "" || t.k === "k" || t.k === "p") break;
    if (t.k === "n") {
      if (n.s === ":" || t.s === "at" && n.k === "k") break;
      vs.push(t.s === "true" || t.s === "false" ? t.s : quote(t.s));
    } else if (t.k === "l") vs.push(t.s[0] >= "A" && t.s[0] <= "Z" ? quote(t.s) : t.s);
    else if (t.k === "s") vs.push(t.s);
    else if ("([{".includes(t.s)) deep++;
    else if (")]}".includes(t.s)) { if (--deep <= 0) break; } else if (!"|,';“”‘’".includes(t.s)) break;
  }
  return vs.length ? `(${vs.join(" ")})` : '("a" "b")';
}

// past is the token after the rule that starts at token i.
function past(p, i) {
  const t = p.t[i];
  if (t.k === "p") return i + 1;
  if (t.s === "in" && isTok(p.t[i + 1], "(")) return (closing(p, i, ")") || i - 1) + 1;
  if (t.s === "in") {
    for (i++; "nls".includes(p.t[i].k || "-") && !isTok(p.t[i + 1], ":");) i++;
    return i;
  }
  return Math.min(i + (t.s === "len" || t.s === "bytes" ? 3 : 2), p.t.length - 1);
}

// closing is the first token s from token i on, or 0.
const closing = (p, i, s) => Math.max(0, p.t.findIndex((t, j) => j >= i && isTok(t, s)));

// whole is the list being read as it should be written: its item, then
// what follows the brackets from token i on, a bare >= 1 being its length.
function whole(p, item, i) {
  let s = (p.at.includes(".") ? lastPart(p.at) + ":" : "") + `[${item}]`;
  for (; i + 1 < p.t.length; i += 2) {
    if (isTok(p.t[i], "len")) i++;
    if (!isCmp(p.t[i]) || p.t[i + 1].k !== "l") break;
    s += " len " + p.text(i, i + 2);
  }
  return isTok(p.t[i], "?") ? s + "?" : s;
}
const isCmp = (t) => t.k === "o" && !!CMP[t.s];

// fieldText is the type and rules of this record's field n, or "".
function fieldText(p, n) {
  for (let i = 0; i + 2 < p.t.length; i++) {
    if (p.t[i].k !== "n" || p.t[i].s !== n || !isTok(p.t[i + 1], ":") || p.t[i + 2].k !== "n") continue;
    let j = i + 3;
    const ends = (t, v) => t.k === "" || t.k === "n" && (isTok(v, ":") || v.k === "k") || t.k === "o" && "]}:".includes(t.s);
    while (!ends(p.t[j], p.t[j + 1])) j++;
    const s = p.text(i + 2, j).replace(/\?$/, "");
    if (s !== n) return s;
  }
  return "";
}

// item is a name for one item of the list being read, tags:[tag:str].
const item = (p) => itemOf(lastPart(p.at));

function itemOf(n) {
  if (n.endsWith("ies") && n.length > 4) return n.slice(0, -3) + "y";
  if (n.endsWith("s") && !n.endsWith("ss") && n.length > 2) return n.slice(0, -1);
  return "x";
}

// keyLike is a key as this record might have it.
function keyLike(p) {
  const n = headName(p.src);
  const i = p.t.findIndex((t, i) => i > 0 && t.k === "n" && p.t[i + 1].s === ":");
  return i > 0 ? `at ${n}/{${p.t[i].s}}` : `at ${n}/{id}, id being a field`;
}

const SWALLOWS = / ([a-z][a-z0-9_]*:|at )/;

// swallowed is the hint when a pattern before the failure holds what looks
// like the fields after it: its closing / was left out.
function swallowed(p) {
  for (const t of p.t.slice(0, p.i)) {
    if (t.k !== "p" || !SWALLOWS.test(t.s)) continue;
    const [w] = words(t.s);
    return `the pattern /${w} has no closing / and runs on into what follows: write /${unanchored(w)[0]}/`;
  }
  return "";
}

const COUNTED = /(^|[^\\])[*+?}]$/;
const ENDED = /(^|[^\\])(\\\\)*\$$/; // by a $ that no \ makes a dollar

// anchors is what a pattern says of its start and its end, "" if nothing.
const anchors = (s) => [s.startsWith("^") && "starts with ^", ENDED.test(s) && "ends with $"].filter(Boolean).join(" and ");

// unanchored is a pattern without its ^ and $, as it is to be written, then
// the loose one: an end that had neither is open, unless the pattern ends in
// a count, which may mean the whole.
function unanchored(s) {
  const from = s.startsWith("^"), to = ENDED.test(s);
  if (!from && !to) return [s, ""];
  s = s.replace(/^\^+/, "");
  if (to) s = s.slice(0, -1);
  if (from && to) return [s || ".{0}", ""];
  if (!s) return [".*", ""];
  if (from ? /\.[*+]$/.test(s) : /^\.[*+]/.test(s)) return [s, ""];
  const group = s.includes("|") ? `(?:${s})` : s;
  const loose = from ? group + ".*" : ".*" + group;
  return COUNTED.test(s) && group === s ? [s, loose] : [loose, ""];
}

// wholeHint is for a pattern that starts with ^ or ends with $: the pattern
// to write.
function wholeHint(s) {
  if (SWALLOWS.test(s)) { // it may have run on past its end
    return "leave out " + [s.startsWith("^") && "the ^", ENDED.test(s) && "the $"].filter(Boolean).join(" and ");
  }
  const [pat, loose] = unanchored(s);
  return `write /${pat}/${loose && `, or /${loose}/ where more may ${s[0] === "^" ? "follow" : "come before"}`}`;
}

// bracketed is a pattern that holds the ] of the list it is in, its closing
// / being put after it or left out: the pattern alone, or null.
function bracketed(t) {
  const m = t.k === "p" && /^([^\s[]*[^\s[\\])\](\s|$)/.exec(t.s);
  return m ? unanchored(m[1])[0] : null;
}

// headHint is for a statement that starts with no name.
function headHint(p) {
  const t = p.peek();
  if (p.src.startsWith("```")) return "a .rec file holds its statements alone: leave out the ``` lines";
  if (t.k === "p" && t.s === "" || t.k === "o" && t.s === "#") return "a comment starts with # and a space";
  if (/^-[ a-z0-9"]/.test(p.src)) return "records go in a .data file; a row here is indented, under its record";
  if (p.hasEquals() || words(p.src).slice(1, -1).includes("at")) return misnamed(wordAt(p, t.i));
  return "a .rec file holds its statements alone; a comment starts with # and a space";
}

// strayHint is for what stands where a field should.
function strayHint(p) {
  const t = p.peek();
  if (ruleAhead(p)) {
    if (isTok(p.t[p.i - 1], "?") && p.last > 0) return `the ? goes after the rule: write ${p.text(p.last, p.i - 1)} ${rule(p)}?`;
    return `a rule follows a field's name and type, as ${item(p)}:str ${rule(p)}`;
  }
  if (t.k === "s" && PATTERNED.test(t.s) && p.i > 1 && p.t[p.i - 1].s === "str") return patternHint(p, t.s.slice(1, -1));
  if (t.k === "s") return 'a value stands only in a rule, as in ("a" "b")';
  if (t.k === "p") return "a comment starts with # and a space";
  if (t.k === "l") {
    if (t.s[0] >= "A" && t.s[0] <= "Z") return misnamed(wordAt(p, t.i));
    const i = t.s.indexOf("..");
    if (i >= 0) return `a range is two rules: write >= ${t.s.slice(0, i)} <= ${t.s.slice(i).replace(/^\.+/, "")}`;
    return `a value stands only in a rule, as >= ${t.s} or in (${t.s})`;
  }
  switch (t.s) {
    case ",": return "a space parts fields, not a comma";
    case "?": return "the ? touches an optional field's type and rules, as note:str?";
    case "==": case "=": return "a fixed value is the one in a list: write in " + choice(p, p.i + 1);
    case "|":
      if (isTok(p.ahead(1), "none")) return `an optional field ends in ?: write ${p.text(p.last, p.i)}?`;
      return 'a choice of values is a rule, as str in ("a" "b")';
    case "[": return "a list is written [x:str], after a field's name, as tags:[tag:str]";
    case "'": case "“": case "‘": return 'a str is in double quotes, as "a"';
    case "`": return "a .rec file holds its statements alone: leave out the ``` lines";
    case "#": return "a comment starts with # and a space";
    case ":":
      if (p.i < 3 || !isTok(p.t[p.i - 2], ":") || p.ahead(1).k !== "n") break;
      return `a field has one type: write ${p.t[p.i - 3].s}:${p.ahead(1).s}${isTok(p.ahead(2), "?") ? "?" : ""}`;
    case ")": case "]": case "}": return `this ${t.s} closes nothing`;
  }
  return "a field is its name, a colon and its type, as note:str";
}

// PATTERNED is a string that means a pattern, not a value.
const PATTERNED = /^"(\/.*|.*[*+^$[\\].*|[^A-Za-z0-9 ])"$/;

// patternHint is for a pattern in quotes after a type.
function patternHint(p, s) {
  if (s.length > 2 && s.startsWith("/") && s.endsWith("/")) s = s.slice(1, -1);
  let why = "a pattern stands between slashes, not quotes: write ";
  if (s.length === 1) {
    why = "a value stands only in a rule; for a str that starts with it write ";
    s = `\\${s}.*`;
  } else s = s.replaceAll("\\/", "/").replaceAll("/", "\\/");
  s = `str /${unanchored(s)[0]}/`;
  const over = p.t[p.i - 2];
  if (isTok(over, "[")) return why + whole(p, `${item(p)}:${s}`, (closing(p, p.i, "]") || p.i) + 1);
  return why + (isTok(over, ":") && p.i > 2 ? p.t[p.i - 3].s + ":" : "") + s;
}

// typeHint is for what stands where a type should.
function typeHint(p) {
  const t = p.peek();
  const w = wordAt(p, t.i).toLowerCase();
  if (t.k === "l" && (BASES.has(w) || p.known.has(w))) return "write " + w;
  if (t.k === "l" && OTHER_NAMES.has(w)) return "write " + OTHER_NAMES.get(w);
  if (t.k === "s" || t.k === "l") return "a choice of values is a rule on a type: write str in " + choice(p, p.i);
  return "the types are " + TYPES;
}

// untyped tells of a type's name, the next token, that names no type: it
// fails when what follows cannot be read either.
function untyped(p, t) {
  if (BASES.has(t.s) || p.known.has(t.s)) return;
  const say = (h) => p.fail("no type " + t.s, h);
  if (["enum", "choice", "oneof", "literal"].includes(t.s)) say("a choice of values is a rule on a type: write str in " + choice(p, p.i + 1));
  if (["list", "array", "set", "strings"].includes(t.s)) say(`a list is written [${item(p)}:str]`);
  if (["optional", "nullable", "maybe"].includes(t.s)) say("an optional field ends in ?, as str?");
  const o = OTHER_NAMES.get(t.s), s = fieldText(p, t.s);
  if (!o && s) {
    p.note(t.i, "no type " + t.s, `${t.s} is a field's name, not a type: write ${p.at.includes(".") ? lastPart(p.at) + ":" : ""}${s}${isTok(p.ahead(1), "?") ? "?" : ""}`);
    return;
  }
  const n = near(t.s, [...TYPES.split(" "), ...[...p.known.keys()].sort()]);
  p.note(t.i, "no type " + t.s, o ? "write " + o : n ? `did you mean ${n}?` : `declare it, as ${t.s} = str, or use one of ${TYPES}`);
}

// bare tells of a field of a name alone, name being short for name:name,
// that says no type, or to which a rule is put. over is what holds it.
function bare(p, over, t) {
  const typed = BASES.has(t.s) || p.known.has(t.s);
  if (ruleAhead(p) && isTok(p.t[p.i - 2], "[")) {
    p.at = over;
    let r = rule(p), i = past(p, p.i);
    const b = bracketed(p.peek()), end = closing(p, i, "]");
    if (b !== null) r = `/${b}/`;
    else if (end) {
      if (end > i) r += " " + p.text(i, end);
      i = end + 1;
    }
    if (typed) {
      p.i--;
      p.fail("a list's item has a name too", "write " + whole(p, `${item(p)}:${t.s} ${r}`, i));
    }
    p.fail("want a field", "a rule follows a field's name and type: write " + whole(p, `${t.s}:str ${r}`, i));
  }
  if (ruleAhead(p)) {
    p.at = over;
    p.fail("want a field", `a rule follows a field's name and type: write ${typed ? `${item(p)}:${t.s}` : t.s + ":str"} ${rule(p)}`);
  }
  if (typed) return;
  const prev = before(p, t) || "k:str";
  const [n] = prev.split(":");
  const v = p.peek();
  const val = v.k === "l" ? v.s : "1";
  const hint = new Map(Object.entries({
    default: "there are no default values, every field being stated: leave it out",
    min: `a bound is a rule: write ${prev} >= ${val}`, minimum: `a bound is a rule: write ${prev} >= ${val}`,
    max: `a bound is a rule: write ${prev} <= ${val}`, maximum: `a bound is a rule: write ${prev} <= ${val}`,
    unique: "write it as an indented line under the record: check Unique: unique " + n,
    required: "every field is required unless it ends in ?: leave it out",
    primary: `the key stands after at, as at x/{${n}}`, key: `the key stands after at, as at x/{${n}}`,
    optional: `an optional field ends in ?: write ${prev}?`, nullable: `an optional field ends in ?: write ${prev}?`,
  })).get(t.s);
  if (hint && (v.k !== "n" || v.s === "at" || p.ahead(1).s === ":" || t.s !== "key")) {
    p.at = over;
    p.i--;
    p.fail("want a field", hint);
  }
  const o = OTHER_NAMES.get(t.s);
  const s = fieldText(p, t.s), at = p.at;
  p.at = over;
  let f = `${!s && o && p.list ? item(p) : t.s}:${s || (o ?? "str")}`;
  if (isTok(p.t[p.i - 2], "[") && p.is("]")) f = whole(p, f, p.i + 1);
  p.at = at;
  p.note(t.i, "no type " + t.s, s && p.list ? `${t.s} is a field's name, not a type: write ${f} and leave out the field ${t.s}`
    : `${t.s} alone is short for ${t.s}:${t.s}: write ${f}${s ? "" : ", or another type"}`);
}

// apart is a type and its arguments, x:money (cur), a space between them
// where the next token, (, should touch: what stands in the parentheses is
// fields of this record and no type.
function apart(p) {
  const t = p.t[p.i - 1];
  if (p.i < 2 || t.k !== "n" || p.t[p.i - 2].s !== ":" || BASES.has(t.s)) return "";
  const args = [];
  for (let i = p.i + 1; ; i++) {
    const a = p.t[i];
    if (a.k === "n" && !BASES.has(a.s) && !p.known.has(a.s)) args.push(a.s);
    else if (isTok(a, ")") && args.length) return `${t.s}(${args.join(" ")})`;
    else if (!isTok(a, ",")) return "";
  }
}

// before is the text of the field before token t, or "".
function before(p, t) {
  const end = p.t.indexOf(t);
  for (let i = p.i - 2; i > 0; i--) if (isTok(p.t[i], ":") && p.t[i - 1].k === "n") return p.text(i - 1, end);
  return "";
}

// insideHint is for a rule after a list, the list starting at token i.
function insideHint(p, i) {
  const n = p.t.slice(i + 1, p.i - 1).filter((t) => isTok(t, ":")).length;
  if (n > 1) return "it goes inside the brackets, after the item it is on";
  let it = p.text(i + 1, p.i - 1);
  const typ = it.slice(it.lastIndexOf(":") + 1);
  if (!n) it = BASES.has(typ) || p.known.has(typ) ? `${item(p)}:${typ}` : `${typ}:${fieldText(p, typ) || "str"}`;
  const v = p.ahead(1);
  if (!["int", "dec", "f64"].includes(typ.split(" ")[0]) && p.peek().k === "o" && v.k === "l" && /^\d+$/.test(v.s)) {
    return "a list's length is len: write " + whole(p, it, p.i);
  }
  return "it goes inside the brackets: write " + whole(p, `${it} ${rule(p)}`, past(p, p.i));
}

// litHint is for what stands where a comparison's value should.
function litHint(p, op) {
  const t = p.peek();
  if (t.k !== "n" || t.s === "at") return `a rule compares with a value, as ${op} 1`;
  if (p.t.some((x, i) => x.k === "n" && x.s === t.s && p.t[i + 1].s === ":")) {
    return `a rule compares with a value, and a check with a field: on an indented line under the record write check C: ${lastPart(p.at)} ${op} ${t.s}`;
  }
  return `a rule compares with a value written out: a str as ${quote(t.s)}, a date as 2027-01-31`;
}

// domainHint is for in and a word that names no record type, from token i.
function domainHint(p, w, i) {
  if (p.i === i + 1 || p.t[i].s !== "(" && p.i === i + 3 && p.t[i + 1].s === ".") {
    const n = near(w, [...p.known.keys()].sort());
    if (n) return `did you mean ${n}?`;
  }
  return "a value to choose is quoted: write in " + choice(p, i);
}

function splitCells(l) {
  const out = [];
  for (let i = 0; i < l.length;) {
    if (l[i] === " " || l[i] === "\t") { i++; continue; }
    if (l[i] === '"') {
      let j = i + 1;
      while (j < l.length && l[j] !== '"') { if (l[j] === "\\") j++; j++; }
      out.push(l.slice(i, Math.min(j + 1, l.length)));
      i = j + 1;
      continue;
    }
    let j = i;
    while (j < l.length && l[j] !== " " && l[j] !== "\t") j++;
    out.push(l.slice(i, j));
    i = j;
  }
  return out;
}

// parse reads a schema's .rec files together, in order, and checks them
// (REC.t): files is [{name, text}]. It throws an Error whose message is the
// Go package's.
export function parse(files) {
  try {
    return parseSchema(files);
  } catch (e) {
    if (e instanceof Fail) throw new Error("rec: " + e.message);
    throw e;
  }
}

// parseSchema reads every statement, then, when all read, checks them; its
// error holds a line for each thing wrong.
function parseSchema(files) {
  const s = new Schema();
  const ss = [];
  const known = new Map();
  for (const f of files) {
    let begun = false;
    f.text.split("\n").forEach((raw, n) => {
      const where = `${f.name}:${n + 1}`;
      const l = stripComment(raw);
      const t = l.trim();
      if (t === "") return;
      if (l[0] !== " " && l[0] !== "\t") {
        ss.push({ head: l, where: [where], rows: [], checks: [], cwhere: [] });
        begun = true;
        const h = headName(l);
        if (h && !known.has(h)) known.set(h, where);
        return;
      }
      if (!begun) { s.errs.push(where + ": an indented line before any statement; a statement starts at the line's start"); return; }
      const st = ss[ss.length - 1];
      if (t === "-" || t.startsWith("- ")) st.rows.push({ c: splitCells(t.slice(1)), where });
      else if (t.startsWith("check ")) { st.checks.push(t.slice(6)); st.cwhere.push(where); }
      else { st.head += "\n" + l; st.where.push(where); }
    });
  }
  for (const st of ss) s.statement(st, known);
  for (const step of ["circles", "lint", "loadRows"]) if (!s.errs.length) s[step]();
  if (s.errs.length) throw fail(s.errs.join("\n"));
  return s;
}

// ------------------------------------------------------------------ the schema

export class Schema {
  constructor() {
    this.errs = []; // what is wrong, as it is found
    this.defs = new Map();
    this.recs = new Map();
    this.order = [];
    this.rowsOf = new Map();
  }

  // types returns the record types, in the file's order.
  types() { return [...this.order]; }
  // keys returns a record type's key templates, [{prefix, hole}].
  keys(t) { return this.recs.get(t).keys.map((k) => ({ prefix: k.prefix, hole: k.hole })); }
  // hold returns "once", "rows" (its rows alone: no store holds a record
  // of it), or "" (put again).
  hold(t) { return this.recs.get(t).hold; }
  // rows returns a record type's rows in the file, [{key, rec}]: records in
  // every stream, beneath what is stored.
  rows(t) { return this.rowsOf.get(t) ?? []; }

  // decode reads a stored row under its key (REC.t, Checks); live also
  // checks what reads records that can change. It throws on a row that is
  // not a record, with the Go package's message.
  decode(key, r, state, live) {
    const v = new View(this, state);
    const rec = v.decodeRecord(r, "", live);
    const rc = this.recs.get(rec.type);
    if (key !== "") v.keyFields(rc, key, new Scope(rec.fields, null), live);
    v.runChecks(rc, rec, key !== "", live);
    return rec;
  }

  // encode lays a record's fields out as its row; decode is what checks it.
  encode(rec, state) { return new View(this, state).encodeRecord(rec); }

  // keyOf is the key a record is stored under, by its type's first
  // template: the prefix and the value of the field its hole names, which
  // a record carries as it carries its own (a decoded one has it from its
  // key).
  keyOf(r) {
    const rc = this.recs.get(r.type);
    if (!rc) throw err(`no record type ${quote(r.type)}`);
    const k = rc.keys[0];
    if (!k.hole) return k.prefix;
    const v = r.fields[k.hole] ?? null;
    if (v === null) throw err(`${r.type}: no ${k.hole}, which its key holds`);
    return k.prefix + text(v);
  }

  // valid is null when v is a value of the named type (a base type or one
  // the schema names), checked as a field of it would be alone, else an
  // Error saying why not.
  valid(name, v) {
    if (!this.defs.has(name) && !BASES.has(name)) return err(`no type ${quote(name)}`);
    const d = this.defs.get(name);
    if (d?.params.length) return err(`${name} takes ${plural(d.params.length, "argument")}, which only a record has`);
    try {
      new View(this, null).decodeItem(named(name), v, new Scope(fields(), null), null, false, name);
      return null;
    } catch (e) { return e; }
  }

  // state is the stream that bodies make ([{key, body}], body a row's
  // bytes), as a state: a record is decoded when a reference first reads
  // it, so the order they came in does not matter. A body that does not
  // decode is no record; an empty one is deleted; the last under a key
  // stands.
  state(bodies) {
    const by = new Map();
    // keys in the order they first appear; the last body under one stands
    for (const b of bodies) by.set(b.key, b.body?.length ? b.body : null);
    const memo = new Map();
    const at = (key) => {
      if (!memo.has(key)) {
        memo.set(key, null); // a record whose checks read itself reads nothing
        const b = by.get(key);
        if (b) try { memo.set(key, this.decode(key, row.decode(b), st, false)); } catch { /* no record */ }
      }
      return memo.get(key);
    };
    const st = {
      get: (t, k) => {
        for (const { prefix } of this.keys(t)) {
          const r = at(prefix + (k === null || k === undefined ? "" : text(k)));
          if (r?.type === t) return r;
        }
        return null;
      },
      each: (t, f) => {
        const pre = this.keys(t).map((k) => k.prefix);
        for (const key of by.keys()) {
          if (!pre.some((x) => key.startsWith(x))) continue;
          const r = at(key);
          if (r?.type === t && !f(r)) return;
        }
      },
    };
    return st;
  }

  immutable(t) { return this.recs.has(t) && this.recs.get(t).hold !== ""; }

  // told runs f, a part of the reading, and keeps the failure that ends it.
  told(f) {
    try { f(); } catch (e) {
      if (!(e instanceof Fail)) throw e;
      this.errs.push(e.message);
    }
  }

  // statement reads one statement: a named type or a record type. Its checks
  // are read whether or not the rest of it is.
  statement(st, known) {
    const n = headName(st.head);
    const where = st.where[0];
    this.told(() => {
      if (n && known.get(n) !== where) throw fail(`${where}: ${n} twice; it is declared at ${known.get(n)}. A record of it goes in a .data file, not here`);
      const p = new Parser(st.head, st.where, n, known, this.errs, lex);
      if (!n || p.t[1].i === p.t[0].end && !p.t[1].after && p.t[1].k === "l") {
        p.at = "";
        p.fail("want a record type's or a named type's name", headHint(p));
      }
      if (n === "at" && p.peek().k === "n" && p.ahead(1).k === "k") {
        p.at = "";
        p.fail("at begins no statement", "indent it, under its record's fields");
      }
      if (n === "check" && !p.t.some((t) => t.k === "k") && !p.hasEquals()) {
        p.at = "";
        p.fail("a check begins no statement", "indent it, under its record");
      }
      p.next();
      if (p.hasEquals()) {
        const d = { params: [], typ: null, where };
        if (p.is("(")) {
          p.next();
          while (!p.is(")")) {
            d.params.push(p.name("a parameter or )", ""));
            if (p.is(",")) p.next();
          }
          p.next();
        }
        if (!p.is("=")) {
          while (!p.is("=")) p.next();
          p.fail("a record's field takes no =", 'a fixed value is a rule, as k:int in (5) or k:str in ("a"), and there are no default values');
        }
        p.next();
        d.typ = p.typ();
        if (st.rows.length || st.checks.length) p.fail("a named type has no rows or checks", "they go under a record type");
        if (p.peek().k !== "") p.fail("trailing", `a named type is one type and its rules, as ${n} = str in ("a" "b")`);
        this.defs.set(n, d);
        return;
      }
      const r = { name: n, where, pos: null, keys: [], hold: "", rows: st.rows, own: new Set(), fields: new Set(), checks: [] };
      r.pos = p.fields("at");
      p.next();
      for (;;) {
        if (p.peek().k !== "k") p.fail("want a key", "at is followed by the record's key, as " + keyLike(p));
        r.keys.push(p.key());
        if (!p.is("|")) break;
        p.next();
      }
      if (p.is("once") || p.is("rows")) r.hold = p.next().s;
      if (p.peek().k !== "") p.fail("trailing", "after the key come only once, rows, or | and another key: fields stand before at, a rule on the record is an indented check line, and a new statement starts at the line's start");
      this.recs.set(n, r);
      this.order.push(n);
    });
    const r = this.recs.get(n);
    st.checks.forEach((c, i) => this.told(() => {
      const x = parseCheck(c, st.cwhere[i], n, known, this.errs);
      if (r?.where === where) r.checks.push(x);
    }));
  }

  // circles refuses a named type that is made of itself.
  circles() {
    const state = new Map(); // 1 while it is followed, 2 after
    const all = (ps) => (ps ?? []).some((p) => p.typ && typs(p.typ) || (p.alts ?? []).some(all));
    const typs = (t) => (t.union ?? []).some(typs) || t.ref !== "" && visit(t.ref) || all(t.row) || all(t.list);
    const visit = (n) => {
      const d = this.defs.get(n);
      if (!d || state.get(n) === 2) return false;
      if (state.get(n) === 1) return true;
      state.set(n, 1);
      const inside = typs(d.typ);
      state.set(n, 2);
      return inside;
    };
    for (const [n, d] of this.defs) {
      if (visit(n)) this.errs.push(`${d.where}: ${n}: a type made of itself; a named type stands for a base type, a list or a row, as ${n} = str`);
    }
  }

  // loadRows reads each record type's rows, as stored rows under their keys:
  // plain fields of base types only, each key once. An error names its row.
  loadRows() {
    for (const name of this.order) {
      const rc = this.recs.get(name);
      if (rc.hold === "rows" && !rc.rows.length) this.errs.push(`${rc.where}: ${name}: held as rows, it has no row; each is an indented line starting "- "`);
      if (!rc.rows.length) continue;
      if (!rc.pos.every((p) => !p.alts && this.flatten(p.typ, null)[0].base)) {
        this.errs.push(`${rc.where}: ${name}: a record with rows has plain fields of base types only; its records go in a .data file instead`);
        continue;
      }
      const seen = new Set();
      for (const { c, where } of rc.rows) {
        this.placed(where, () => {
          const [k, rec] = this.loadRow(rc, c, `${name}: row ${c.join(" ")}: `);
          if (seen.has(k)) throw fail(`${name}: two rows under ${k}`);
          seen.add(k);
          if (!this.rowsOf.has(name)) this.rowsOf.set(name, []);
          this.rowsOf.get(name).push({ key: k, rec });
        });
      }
    }
  }

  // loadRow reads one row: its key and record; at begins its errors.
  loadRow(rc, cells, at) {
    if (cells.length !== rc.pos.length) {
      throw fail(`${at}${plural(cells.length, "value")} for ${plural(rc.pos.length, "field")}: ${rc.pos.map((p) => p.name).join(" ")}; a str with a space is quoted`);
    }
    const items = [rc.name];
    let k = rc.keys[0].prefix;
    rc.pos.forEach((p, i) => {
      if (!cells[i].startsWith('"') && cells[i].includes('"')) throw fail(at + "a bare cell holds no quote");
      const { base } = this.flatten(p.typ, null)[0];
      let v;
      try { v = literal(base, cells[i]); } catch (e) { throw fail(`${at}${p.name}: ${misread(base, cells[i], e)}`); }
      items.push(v);
      if (p.name === rc.keys[0].hole) k += text(v);
    });
    try { return [k, this.decode(k, items, null, false)]; } catch (e) { throw fail(at + e.message); }
  }

  // flatten follows named types to the term they stand for, gathering their
  // constraints, each with its arguments bound: [term, bind, [{c, bind}]].
  flatten(t, bind) {
    const cs = [];
    for (;;) {
      for (const c of t.cons) cs.push({ c, bind });
      const d = this.defs.get(t.ref);
      if (!d) return [t, bind, cs];
      const nb = new Map();
      d.params.forEach((prm, i) => {
        if (i >= t.args.length) return; // the lint tells of it
        let a = t.args[i];
        if (bind && bind.has(a)) a = bind.get(a);
        nb.set(prm, a);
      });
      t = d.typ;
      bind = nb;
    }
  }

  firstKinds(alt) { return alt[0].typ ? this.kinds(alt[0].typ, null) : ["none"]; }

  kinds(t, bind) {
    const [term, b] = this.flatten(t, bind);
    if (term.base) return [term.base];
    if (term.ref) return ["row:" + term.ref];
    if (term.union) return term.union.flatMap((m) => this.kinds(m, b));
    return ["row"];
  }

  itemKind(v) {
    if (Array.isArray(v) && v.length > 0 && typeof v[0] === "string" && this.recs.has(v[0])) return "row:" + v[0];
    return rowKind(v);
  }

  fits(ks, v) {
    const k = this.itemKind(v);
    return ks.some((x) => x === k || x === "row" && rowKind(v) === "row");
  }

  // ---------------------------------------------------------------- lint

  // placed runs a part of the lint and keeps its failure, naming where it
  // is; the lint goes on with what comes after.
  placed(where, f) {
    try { f(); } catch (e) {
      if (!(e instanceof Fail)) throw e;
      this.errs.push(`${where}: ${e.message}`);
    }
  }

  // Every named type is checked as it is written, used or not, its
  // parameters standing for the fields a use will give them; then every
  // record type.
  lint() {
    for (const [name, d] of this.defs) this.placed(d.where, () => this.lintType(d.typ, null, [new Set(d.params)], name));
    for (const name of this.order) this.lintRec(this.recs.get(name));
    if (this.errs.length) return;
    for (const name of this.order) {
      const r = this.recs.get(name);
      this.placed(r.where, () => this.lintDepth(r));
    }
  }

  // lintDepth refuses a record type with a row deeper than a ROW row holds.
  // A record type within itself is not followed round: how deep its records
  // go is theirs, and ROW's to refuse.
  lintDepth(r) {
    const within = new Set([r.name]);
    const deeper = (level, at) => {
      if (level === MAX_LEVELS) throw fail(`${at}: a row at level ${level + 1}; ROW holds ${MAX_LEVELS}`);
      return level + 1;
    };
    const walk = (ps, level, at) => {
      for (const p of ps) {
        for (const a of p.alts ?? []) walk(a, level, at);
        if (p.typ) item(p.typ, level, at + "." + p.name);
      }
    };
    const item = (t0, level, at) => {
      const [t] = this.flatten(t0, null);
      if (t.ref) {
        level = deeper(level, at);
        if (!within.has(t.ref)) {
          within.add(t.ref);
          walk(this.recs.get(t.ref).pos, level, at);
          within.delete(t.ref);
        }
      } else if (t.row) walk(t.row, deeper(level, at), at);
      else if (t.list) {
        level = deeper(level, at);
        if (t.list.length > 1) level = deeper(level, at); // each element a row of them
        walk(t.list, level, at);
      } else if (t.union) for (const m of t.union) item(m, level, at);
    };
    walk(r.pos, 1, r.name);
  }

  // lintRec checks one record type: each field, its keys, then each check.
  lintRec(r) {
    collect(r.pos, r.own);
    collect(r.pos, r.fields);
    const scope = new Set();
    for (const p of r.pos) {
      this.placed(p.where, () => this.lintPos([p], [scope], r.name));
      collect([p], scope); // what comes after may name it, right or wrong
    }
    r.keys.forEach((_, i) => this.placed(r.where, () => this.lintKey(r, i)));
    for (const c of r.checks) this.placed(c.where, () => this.lintCheck(r, c));
  }

  // lintKey checks a record type's i'th key template.
  lintKey(r, i) {
    const a = r.keys[i];
    if (a.hole) r.fields.add(a.hole); // a field the key declares, or the record's own
    r.keys.forEach((b, j) => {
      if (i !== j && a.prefix.startsWith(b.prefix)) throw fail(`${r.name}: key ${a.prefix}... overlaps ${b.prefix}...; each template starts its own way`);
    });
    if (!a.hole) return;
    let t = a.typ;
    if (!t) {
      t = fieldType(r, a.hole);
      if (t) {
        const [term] = this.flatten(t, null);
        if (!term.base) throw fail(`${r.name}: the hole {${a.hole}} is of a base type, as a key's text is read; ${a.hole} is ${article(kindName(term))}`);
        return;
      }
      if (r.own.has(a.hole)) return;
      if (!this.defs.has(a.hole) && !BASES.has(a.hole)) {
        const n = near(a.hole, [...r.own].sort());
        throw fail(`${r.name}: the hole {${a.hole}} names no field and no type; declare it there, as {${a.hole}:str}${n && `, or write {${n}}`}`);
      }
      t = named(a.hole);
    }
    if (!this.flatten(t, null)[0].base) throw fail(`${r.name}: the hole {${a.hole}} is of a base type, as a key's text is read`);
    this.lintType(t, null, [new Set()], r.name + " key " + a.hole);
  }

  lintPos(ps, scope, at) {
    const cur = scope[scope.length - 1];
    for (const p of ps) {
      if (!p.alts) {
        if (p.typ) {
          if (cur.has(p.name)) throw fail(`${at}: ${p.name} twice; each field has a name of its own`);
          this.lintType(p.typ, null, scope, at + "." + p.name);
          cur.add(p.name);
        }
        continue;
      }
      const kinds = new Set();
      const names = new Set();
      for (const a of p.alts) {
        if (a[0].alts) throw fail(`${at}: an alternative starts with a group or an optional field; its first item tells it apart, so it is a plain field`);
        for (const k of this.firstKinds(a)) {
          if (kinds.has(k) || (k === "row" && [...kinds].some((x) => x.startsWith("row:"))) || (k.startsWith("row:") && kinds.has("row"))) {
            throw fail(`${at}: two alternatives start with a ${k}, and the first item tells them apart; make them one field, or start each with its own type`);
          }
          kinds.add(k);
        }
        const fs = new Set();
        collect(a, fs);
        for (const f of fs) {
          if (names.has(f)) throw fail(`${at}: ${f} in two alternatives`);
          names.add(f);
        }
        this.lintPos(a, scope, at);
      }
    }
  }

  lintType(t, bind, scope, at) {
    const seen = (n) => scope.some((s) => s.has(n));
    for (const a of t.args) {
      if (!seen(a) && !(bind && bind.get(a))) throw fail(`${at}: ${a} names no field before it; a type's argument is a field that stands earlier in the record`);
    }
    const d0 = this.defs.get(t.ref);
    if (d0 && t.args.length !== d0.params.length) throw fail(`${at}: ${t.ref} takes ${plural(d0.params.length, "argument")}`);
    const [term] = this.flatten(t, bind);
    const kind = kindName(term);
    const lit = (base, l) => {
      try { literal(base, l); } catch (e) { throw fail(`${at}: ${misread(base, l, e)}`); }
    };
    for (const c of t.cons) {
      if (c.pat) {
        if (term.base !== "str") throw fail(`${at}: a pattern matches a str, not ${article(kind)}; an int's bounds are written >= 0 <= 9`);
      } else if (c.bytes) {
        if (term.base !== "str" && term.base !== "bin") throw fail(`${at}: bytes counts a str's or a bin's bytes, not ${article(kind)}'s${term.base ? "" : "; a list's or a row's items are its len"}`);
        lit("int", c.lit);
      } else if (c.count) {
        if (!term.row && !term.list) throw fail(`${at}: len counts a row's items, not ${article(kind)}'s${term.base === "str" ? `; a str's length is its bytes: write bytes ${c.op} ${c.lit}` : ""}`);
        lit("int", c.lit);
      } else if (c.op) {
        if (!term.base) throw fail(`${at}: ${c.op} compares values, not ${article(kind)}`);
        lit(term.base, c.lit);
      } else if (c.isScale) {
        if (term.base !== "dec") throw fail(`${at}: scale is a dec's, not ${article(kind)}'s; write dec scale 2`);
        if (c.scale && !(/^[0-9]+$/.test(c.scale) && +c.scale <= 15)) throw fail(`${at}: scale ${c.scale} is not 0 to 15`);
      } else if (c.isIn) {
        if (!term.base) throw fail(`${at}: in lists values, not ${article(kind)}; put it on the item, as [x:str in ("a" "b")]`);
        for (const e of c.elems) if (!e.table) lit(term.base, e.lit);
      }
      if (c.isScale && c.table) {
        let k = c.key;
        if (bind && bind.has(k)) k = bind.get(k);
        if (!seen(k)) throw fail(`${at}: scale looks up ${k}, which names no field before it`);
        if (!this.immutable(c.table)) throw fail(`${at}: scale looks up ${c.table}, which can change; a scale reads a record held once`);
      }
      for (const e of c.elems ?? []) {
        if (e.table && !this.recs.has(e.table)) throw fail(`${at}: in ${e.table}, which is no record type but a named type; make it the field's type, as x:${e.table}`);
      }
    }
    if (t.ref && this.defs.has(t.ref)) {
      const d = this.defs.get(t.ref);
      const nb = new Map();
      d.params.forEach((prm, i) => {
        let a = t.args[i];
        if (bind && bind.has(a)) a = bind.get(a);
        nb.set(prm, a);
      });
      this.lintType(d.typ, nb, scope, at);
    } else if (t.row) this.lintPos(t.row, [...scope, new Set()], at);
    else if (t.list) this.lintPos(t.list, [...scope, new Set()], at);
    else if (t.union) {
      const ks = new Set();
      for (const m of t.union) {
        this.lintType(m, bind, scope, at);
        const [mt] = this.flatten(m, bind);
        if (!mt.ref || !this.recs.has(mt.ref)) throw fail(`${at}: a union is of record types, as (x | p | n); for others, a group`);
        for (const k of this.kinds(m, bind)) {
          if (ks.has(k)) throw fail(`${at}: two alternatives are a ${k}`);
          ks.add(k);
        }
      }
    }
  }

  // kind is what a check's expression is known to give: number, list, or a
  // base type; "" for what only a record tells.
  kind(r, x) {
    if (x.t === "lit") return x.v === null ? "" : num(x.v) ? "number" : row.typeName(x.v);
    if (x.t === "un") return ["-", "sum", "len"].includes(x.op) ? "number" : "bool";
    if (x.t === "bin") return x.op === "+" || x.op === "-" ? "number" : "bool";
    if (x.t !== "path" || x.names.length > 1) return "";
    const n = x.names[0];
    let t = fieldType(r, n);
    for (const k of r.keys) if (!t && k.hole === n && !r.own.has(n)) t = k.typ ?? named(n);
    if (!t) return "";
    const [term] = this.flatten(t, null);
    return term.base === "int" || term.base === "dec" ? "number" : term.list ? "list" : term.base;
  }

  // lintKinds refuses what no record could pass or what would fail on every
  // one: a comparison of two kinds, a sum of what is no number, a list's
  // function on a value.
  lintKinds(r, x, say) {
    if (x.t === "bin") {
      if (x.op === "and" || x.op === "or") return;
      const a = this.kind(r, x.l), b = this.kind(r, x.r);
      if (x.op === "+" || x.op === "-") {
        for (const [k, y] of [[a, x.l], [b, x.r]]) if (k && k !== "number") say(`${shown(y)} is ${article(k)}, and ${x.op} takes numbers`);
        return;
      }
      if (!a || !b || a === b) return;
      let hint = "fields of one type compare";
      if (x.l.t === "path" && x.r.t === "lit" && x.r.v !== null) {
        const val = a === "str" ? quote(text(x.r.v)) : a === "bool" ? "true" : text(x.r.v);
        hint = `a rule on the field does it, as ${x.l.names[0]}:${a === "number" ? "int" : a} ${x.op === "==" ? `in (${val})` : `${x.op} ${val}`}`;
      }
      say(`${shown(x.l)} is ${article(a)} and ${shown(x.r)} ${article(b)}: they never compare; ${hint}`);
    } else if (x.t === "un" && !["not", "-", "unique"].includes(x.op)) {
      const k = this.kind(r, x.x), f = shown(x.x);
      if (k === "str" && x.op === "len") say(`len counts a list, and ${f} is a str; its length is a rule on the field, as ${f}:str bytes <= 10`);
      if (k && k !== "list") say(`${x.op} takes a list, and ${f} is ${article(k)}`);
    }
  }

  lintCheck(r, c) {
    const say = (m) => { throw fail(`${r.name}: ${c.name}: ${m}`); };
    const has = () => [...new Set([...r.pos.map((p) => fieldOf(p).name), ...r.keys.map((k) => k.hole)])].filter(Boolean).join(", ");
    const walk = (x) => {
      switch (x.t) {
        case "un":
          if (x.op === "unique") {
            c.live = true;
            if (x.x.t !== "path") say("unique takes a field, as unique name");
          }
          walk(x.x);
          break;
        case "bin":
          walk(x.l);
          walk(x.r);
          break;
        case "path": {
          const n = x.names[0];
          if (r.fields.has(n)) {
            c.keyed = c.keyed || !r.own.has(n);
            this.lintPath(say, "", everyField(r), x.names);
          } else if (this.recs.has(n)) say(`${n} is no field of ${r.name}; a record is ${n}[key], or ${n}[] for one under a key with no hole`);
          else if (n === "today" || n === "now") say(`${n} is no field of ${r.name}; a check reads no clock: leave the check out`);
          else say(`${n} is no field of ${r.name}; it has ${has()}, and a string is quoted, ${quote(n)}`);
          break;
        }
        case "look": {
          const t = this.recs.get(x.table), T = x.table;
          if (!t && r.fields.has(T)) say(`${T}[...] reads no record type; ${T} is a field, and a field has no parts to index: what a str holds is a rule on it, as ${T}:str /[a-z]+/`);
          if (!t) say(`${T}[...] reads no record type; the record types are ${this.order.join(", ")}`);
          if (!x.key && t.keys[0].hole) say(`${T}[] names no one record: ${T} has a record per key, ${T}[key]`);
          if (x.key && !t.keys[0].hole) say(`${T} has one record, ${T}[]; it takes no key`);
          if (!this.immutable(T)) c.live = true;
          if (x.key) walk(x.key);
          this.lintPath(say, shown({ ...x, names: [] }), everyField(t), x.names);
          break;
        }
      }
      this.lintKinds(r, x, say);
    };
    walk(c.x);
  }

  // lintPath follows a check's path by the types, as path does along a
  // record: names, one after another, from the fields ps of what at shows. A
  // name that is no field there would read as none on every record, and a sum
  // of it as 0, so it is refused.
  lintPath(say, at, ps, names) {
    names.forEach((n, i) => {
      const ts = []; // n's, one for each record of a union that has it
      const has = new Set();
      eachField(ps, (p) => {
        if (p.name === n) ts.push(p.typ);
        has.add(p.name);
      });
      if (!ts.length) {
        const m = near(n, has);
        say(`${at} has no field ${n}; it has ${[...has].join(", ") || "none"}${m && `; did you mean ${m}?`}`);
      }
      at = at ? `${at}.${n}` : n;
      ps = ts.flatMap((t) => this.inside(t));
      const rest = names.slice(i + 1);
      if (rest.length && !ps.length) say(this.pastValue(ts[0], at, rest));
    });
  }

  // pastValue is for a path that goes on, by rest, past a value, which has
  // no fields: at shows the value, of type t.
  pastValue(t, at, rest) {
    const [term, , cs] = this.flatten(t, null);
    const path = rest.join(".");
    if (term.list) return `${at} is a list of values, not of rows, and is named alone; write ${at}, not ${at}.${path}`;
    let hint = `write ${at}, not ${at}.${path}`;
    for (const { c } of cs) {
      for (const e of c.elems ?? []) {
        const r = this.recs.get(e.table);
        if (r && !e.field) eachField(everyField(r), (p) => { if (p.name === rest[0]) hint = `it names ${article(r.name)} record: write ${r.name}[${at}].${path}`; });
      }
    }
    return `${at} is ${article(kindName(term))}, which has no fields; ${hint}`;
  }

  // inside is the fields a path goes on to in a value of type t: a row's or
  // a carried record's, those of each record of a union, and of a list its
  // elements'. A base value has none.
  inside(t) {
    const [term] = this.flatten(t, null);
    if (this.recs.has(term.ref)) return this.recs.get(term.ref).pos;
    if (term.row) return term.row;
    if (term.list?.length === 1 && !term.list[0].alts) return this.inside(term.list[0].typ); // the item itself
    return term.list ?? (term.union ?? []).flatMap((m) => this.inside(m));
  }
}

// everyField is a record's fields under its key, which may declare one.
function everyField(r) {
  const ps = [...r.pos];
  for (const k of r.keys) {
    let own = !k.hole;
    eachField(r.pos, (p) => { own = own || p.name === k.hole; });
    if (!own) ps.push({ name: k.hole, typ: k.typ ?? named(k.hole), alts: null });
  }
  return ps;
}

// eachField calls f with each field among ps, in a group or not.
function eachField(ps, f) {
  for (const p of ps) {
    for (const a of p.alts ?? []) eachField(a, f);
    if (p.name) f(p);
  }
}

// ROW's four levels (ROW.t), the record itself the first.
const MAX_LEVELS = 4;

// kindName is what a term is, for a message: its base type, list or row.
const kindName = (t) => t.base || (t.list ? "list" : "row");
const article = (w) => (w === "f64" || w !== "" && w !== "utc" && "aeiou".includes(w[0]) ? "an " : "a ") + w;
const plural = (n, w) => `${n} ${w}${n === 1 ? "" : "s"}`;

function collect(ps, into) {
  for (const p of ps) {
    if (p.alts) for (const a of p.alts) collect(a, into);
    else if (p.name) into.add(p.name);
  }
}

// ------------------------------------------------------------------ values

// text is a value as it reads in a key or a message.
function text(v) {
  if (v === null || v === undefined) return "none";
  if (typeof v === "string") return v;
  if (v instanceof dec.Big) return v.text();
  try { return row.formatValue(v); } catch { return String(v); }
}

// eq: two values that are not rows are the same; numbers by value, across
// scales (1.0 is 1.00).
function eq(a, b) {
  try { return compare(a, b) === 0; } catch { /* not of one ordered kind */ }
  if (a === null || typeof a === "boolean") return a === b;
  if (a instanceof Uint8Array && b instanceof Uint8Array) return a.length === b.length && a.every((x, i) => x === b[i]);
  return false;
}

// compare orders two values of one kind: numbers (ints and decimals) by
// value, dates, times, durations, instants, floats, and strings by their
// characters' code points (UTF-8's byte order, as Go's).
function compare(a, b) {
  const r = (x, y) => (x < y ? -1 : x > y ? 1 : 0);
  const n = num(a), m = num(b);
  if (n && m) return n.cmp(m);
  const kind = (x, y, C) => x instanceof C && y instanceof C;
  if (kind(a, b, row.Day)) return r(a.days, b.days);
  if (kind(a, b, row.TimeOfDay) || kind(a, b, row.Duration)) return r(a.ms, b.ms);
  if (kind(a, b, Date)) return r(a.getTime(), b.getTime());
  if (kind(a, b, row.Float)) return r(a.value, b.value);
  if (typeof a === "string" && typeof b === "string") {
    const x = [...a], y = [...b];
    for (let i = 0; i < x.length && i < y.length; i++) {
      if (x[i] !== y[i]) return r(x[i].codePointAt(0), y[i].codePointAt(0));
    }
    return r(x.length, y.length);
  }
  throw fail(`cannot compare ${text(a)} with ${text(b)}`);
}

function literal(base, s) {
  if (base === "str" && !s.startsWith('"')) return s;
  return row.parseValue(base, s);
}

const rowKind = (v) => (v === null || v === undefined ? "none" : row.typeName(v));

class Scope {
  constructor(f, up) { this.f = f; this.up = up; }
  look(n) {
    for (let s = this; s; s = s.up) if (n in s.f) return s.f[n];
    return null;
  }
}

function truthy(v) {
  if (v === null || v === undefined) return false;
  if (typeof v === "boolean") return v;
  if (typeof v === "number") return v !== 0;
  if (typeof v === "string") return v !== "";
  if (v instanceof row.Decimal) return v.mantissa !== 0;
  if (v instanceof dec.Big) return v.sign() !== 0;
  if (Array.isArray(v)) return v.length > 0;
  return true;
}

const posName = (p) => (p.alts ? "one of " + p.alts.map((a) => (a[0].typ ? a[0].name : "none")).join(" | ") : p.name);
const err = (m) => new Error(m);

// ------------------------------------------------------------------ the view

// View is a stream's records with the .rec's rows beneath them: a stored
// record at a row's key stands in its place (REC.t, Holding).
class View {
  constructor(s, st) { this.s = s; this.st = st; }

  keyOf(t, r) {
    const h = this.s.recs.get(t).keys[0].hole;
    return h ? text(r.fields[h] ?? null) : "";
  }

  // get is the record of type t at key k: the stored one, else the .rec's
  // row; a type held as rows is its rows alone, whatever is stored. For a
  // type whose key has a hole, a none k names no record.
  get(t, k) {
    if ((k === null || k === undefined) && this.s.recs.get(t).keys[0].hole) return null;
    if (this.st && this.s.recs.get(t).hold !== "rows") {
      const r = this.st.get(t, k);
      if (r) return r;
    }
    const ks = k === null || k === undefined ? "" : text(k);
    for (const x of this.s.rows(t)) if (this.keyOf(t, x.rec) === ks) return x.rec;
    return null;
  }

  each(t, f) {
    const stored = new Set();
    let stop = false;
    if (this.st && this.s.recs.get(t).hold !== "rows") {
      this.st.each(t, (r) => {
        stored.add(this.keyOf(t, r));
        if (!f(r)) stop = true;
        return !stop;
      });
    }
    for (const x of this.s.rows(t)) {
      if (stop) return;
      if (!stored.has(this.keyOf(t, x.rec))) stop = !f(x.rec);
    }
  }

  scaleOf(bc, sc) {
    const c = bc.c;
    if (c.scale) return parseInt(c.scale, 10);
    let k = c.key;
    if (bc.bind && bc.bind.has(k)) k = bc.bind.get(k);
    const kv = sc.look(k);
    if (kv === null) throw err(`${k} is none, so it names no ${c.table}`);
    const r = this.get(c.table, kv);
    if (!r) throw err(`${text(kv)} is not in ${c.table}`);
    const d = r.fields[c.field];
    if (typeof d !== "number") throw err(`${c.table}[${text(kv)}].${c.field} is not an int`);
    return d;
  }

  // constrain runs one constraint on a ROW item.
  constrain(bc, base, item, sc, live) {
    const c = bc.c;
    if (c.pat) {
      if (typeof item !== "string" || !c.pat.test(item)) {
        const whole = typeof item === "string" && new RegExp(c.src, "su").test(item) ? "; a pattern is for the whole value, its start and end too" : "";
        throw err(`${quote(text(item))} does not match /${c.src}/${whole}`);
      }
    } else if (c.count) {
      // a row's items, a str's UTF-8 bytes, a bin's bytes
      const got = typeof item === "string" ? te.encode(item).length : item.length;
      const what = Array.isArray(item) ? "items" : "bytes";
      if (!CMP[c.op](compare(got, parseInt(c.lit, 10)))) throw err(`${got} ${what}, not ${c.op} ${c.lit}`);
    } else if (c.op) {
      const lit = literal(base, c.lit);
      let holds = !eq(item, lit);
      if (c.op !== "!=") { // a bool and a bin have no order, but are another or not
        try { holds = CMP[c.op](compare(item, lit)); } catch (e) { throw err(e.message); }
      }
      if (!holds) throw err(`${text(item)} is not ${c.op} ${c.lit}`);
    } else if (c.isScale) {
      const n = this.scaleOf(bc, sc);
      if (!(item instanceof row.Decimal) || item.scale !== n) throw err(`${text(item)} is not at scale ${n}: it has ${plural(n, "digit")} after the point`);
    } else if (c.isIn) {
      if (!live && c.elems.some((e) => e.table && !this.s.immutable(e.table))) return;
      const names = [], lits = [];
      for (const e of c.elems) {
        if (!e.table) {
          if (eq(literal(base, e.lit), item)) return; // lint read the literal
          names.push(e.lit);
          lits.push(e.lit);
        } else if (!e.field) {
          if (this.get(e.table, item)) return;
          names.push(e.table);
        } else {
          let found = false;
          this.each(e.table, (r) => { found = eq(r.fields[e.field] ?? null, item); return !found; });
          if (found) return;
          names.push(e.table + "." + e.field);
        }
      }
      const n = typeof item === "string" ? near(quote(item), lits) : "";
      throw err(`${text(item)} is not in ${names.join(" ")}${n && `; did you mean ${n}?`}`);
    }
  }

  // ---------------------------------------------------------------- decode

  // runChecks runs a record's checks: those reading what can change only
  // live, and those reading a field only a key holds only under a key.
  runChecks(rc, rec, keyed, live) {
    for (const c of rc.checks) {
      if (c.live && !live || c.keyed && !keyed) continue;
      this.runCheck(rc, c, rec);
    }
  }

  // decodeNested reads a record carried inside another (an edit's
  // replacement): its own checks run, as it has no key of its own.
  decodeNested(r, only, live) {
    const rec = this.decodeRecord(r, only, live);
    this.runChecks(this.s.recs.get(rec.type), rec, false, live);
    return rec;
  }

  decodeRecord(r, only, live) {
    if (!Array.isArray(r) || r.length === 0) throw err("an empty row");
    const name = typeof r[0] === "string" ? r[0] : "";
    const rc = this.s.recs.get(name);
    if (!rc || (only && name !== only)) throw err(`no record type ${quote(name)} here`);
    const f = fields();
    const n = this.decodePos(rc.pos, r, 1, new Scope(f, null), null, live, name);
    if (n !== r.length) throw err(`${name}: ${r.length} items, not ${n}`);
    return { type: name, fields: f };
  }

  decodePos(ps, r, i, sc, bind, live, at) {
    for (const p of ps) {
      if (i >= r.length) throw err(`${at}: the row ends where ${posName(p)} is due`);
      if (p.alts) {
        let chosen = null;
        for (const a of p.alts) {
          for (const q of a) if (q.name) sc.f[q.name] = null;
          if (this.s.fits(this.s.firstKinds(a), r[i])) chosen = a;
        }
        if (!chosen) throw err(`${at}: ${article(rowKind(r[i]))}, not ${posName(p)}`);
        i = this.decodePos(chosen, r, i, sc, bind, live, at);
        continue;
      }
      if (!p.typ) {
        if (r[i] !== null) throw err(`${at}: ${article(rowKind(r[i]))} where none is due`);
        i++;
        continue;
      }
      sc.f[p.name] = this.decodeItem(p.typ, r[i], sc, bind, live, at + "." + p.name);
      i++;
    }
    return i;
  }

  decodeElem(list, el, sc, bind, live, at) {
    if (list.length === 1 && !list[0].alts) return this.decodeItem(list[0].typ, el, sc, bind, live, at);
    let er = [el];
    if (list.length > 1) {
      if (!Array.isArray(el)) throw err(`${at}: an element that is not a row`);
      er = el;
    }
    const f = fields();
    const n = this.decodePos(list, er, 0, new Scope(f, sc), bind, live, at);
    if (n !== er.length) throw err(`${at}: an element of ${er.length} items, not ${n}`);
    return { type: "", fields: f };
  }

  decodeItem(t, item, sc, bind, live, at) {
    const [term, tb, cs] = this.s.flatten(t, bind);
    let app = item;
    if (term.base) {
      if (rowKind(item) !== term.base) throw err(`${at}: ${article(rowKind(item))}, not ${article(term.base)}`);
    } else if (term.ref) {
      if (!Array.isArray(item)) throw err(`${at}: ${article(rowKind(item))}, not a row`);
      try { app = this.decodeNested(item, term.ref, live); } catch (e) { throw Object.assign(err(`${at}: ${e.message}`), e.check ? { check: e.check } : {}); }
    } else if (term.row) {
      if (!Array.isArray(item)) throw err(`${at}: ${article(rowKind(item))}, not a row`);
      const f = fields();
      const n = this.decodePos(term.row, item, 0, new Scope(f, sc), tb, live, at);
      if (n !== item.length) throw err(`${at}: ${item.length} items, not ${n}`);
      app = { type: "", fields: f };
    } else if (term.list) {
      if (!Array.isArray(item)) throw err(`${at}: ${article(rowKind(item))}, not a row`);
      app = item.map((el) => this.decodeElem(term.list, el, sc, tb, live, at));
    } else if (term.union) {
      let m = null;
      for (const u of term.union) if (this.s.fits(this.s.kinds(u, tb), item)) m = u;
      if (!m) throw err(`${at}: ${article(this.s.itemKind(item))}, none of its alternatives`);
      app = this.decodeItem(m, item, sc, tb, live, at);
    }
    for (const bc of cs) {
      try { this.constrain(bc, term.base, item, sc, live); } catch (e) { throw err(`${at}: ${e.message}`); }
    }
    return app;
  }

  keyFields(rc, key, sc, live) {
    for (const k of rc.keys) {
      if (!k.hole) {
        if (key === k.prefix) return;
        continue;
      }
      if (!key.startsWith(k.prefix) || key.length === k.prefix.length) continue;
      const hv = key.slice(k.prefix.length);
      const own = rc.own.has(k.hole);
      if (own) {
        const f = sc.f[k.hole] ?? null;
        if (f === null) throw err(`${rc.name}: key says ${k.hole} ${quote(hv)}, the row has none`);
        if (text(f) !== hv) throw err(`${rc.name}: key says ${k.hole} ${quote(hv)}, the row ${text(f)}`);
        if (!k.typ) return; // the field's own type checked it
      }
      const t = k.typ ?? named(k.hole);
      // the hole's text read as its type's base: {n:int} under a/5 is 5
      const { base } = this.s.flatten(t, null)[0];
      let val;
      try { val = literal(base, hv); } catch (e) { throw err(`${rc.name} key ${k.hole}: ${misread(base, hv, e)}`); }
      this.decodeItem(t, val, sc, null, live, rc.name + " key " + k.hole);
      if (!own) sc.f[k.hole] = val;
      return;
    }
    throw err(`${rc.name} does not belong under ${key}`);
  }

  // ---------------------------------------------------------------- encode

  encodeRecord(r) {
    const rc = this.s.recs.get(r.type);
    if (!rc) throw err(`no record type ${r.type}`);
    return this.encodePos(rc.pos, new Scope(r.fields, null), null, [r.type], r.type);
  }

  encodePos(ps, sc, bind, out, at) {
    for (const p of ps) {
      if (p.alts) {
        let fit = null;
        for (const a of p.alts) {
          if (!a[0].typ) { if (!fit) fit = a; }
          else if ((sc.f[a[0].name] ?? null) !== null) { fit = a; break; }
        }
        if (!fit) throw err(`${at}: ${posName(p)} missing`);
        out = this.encodePos(fit, sc, bind, out, at);
        continue;
      }
      if (!p.typ) { out.push(null); continue; }
      out.push(this.encodeItem(p.typ, sc.f[p.name] ?? null, sc, bind, at + "." + p.name));
    }
    return out;
  }

  encodeItem(t, x, sc, bind, at) {
    const [term, tb] = this.s.flatten(t, bind);
    if (x === null) throw err(`${at}: missing`);
    if (term.base) return x;
    if (term.ref) {
      if (!x || x.type !== term.ref) throw err(`${at}: not a ${term.ref} record`);
      return this.encodeRecord(x);
    }
    if (term.row) {
      if (!x || !x.fields) throw err(`${at}: not a row`);
      return this.encodePos(term.row, new Scope(x.fields, sc), tb, [], at);
    }
    if (term.list) {
      if (!Array.isArray(x)) throw err(`${at}: not a list`);
      return x.map((el) => {
        if (term.list.length === 1 && !term.list[0].alts) return this.encodeItem(term.list[0].typ, el, sc, tb, at);
        if (!el || !el.fields) throw err(`${at}: an element that is not a row`);
        const e = this.encodePos(term.list, new Scope(el.fields, sc), tb, [], at);
        return term.list.length === 1 ? e[0] : e;
      });
    }
    if (term.union) {
      if (x && x.type) {
        for (const m of term.union) {
          const [mt] = this.s.flatten(m, tb);
          if (mt.ref === x.type) return this.encodeItem(m, x, sc, tb, at);
        }
      }
      throw err(`${at}: fits none of its alternatives`);
    }
    throw err(`${at}: no term`);
  }

  // ---------------------------------------------------------------- checks

  runCheck(rc, c, rec) {
    // the error names its check, e.check: a program words the refusal by it
    const refuse = (m) => Object.assign(err(m), { check: c.name });
    let got;
    try { got = this.eval(c.x, rec); } catch (e) { throw refuse(`${rc.name}: ${c.name}: ${e.message}`); }
    if (!truthy(got)) throw refuse(`${rc.name}: ${c.name} (${c.src}) does not hold${this.given(rc, c, rec)}`);
  }

  // given is what a check that does not hold read: each field and lookup in
  // it with its value.
  given(rc, c, rec) {
    const out = new Set();
    const add = (x) => {
      let y;
      try { y = this.eval(x, rec); } catch { return; }
      if (Array.isArray(y) || y?.fields) return;
      out.add(`${shown(x)} is ${typeof y === "string" ? quote(y) : text(y)}`);
    };
    const walk = (x) => {
      if (x.t === "un" && x.op === "unique") {
        if (!this.unique(x.x, rec)) out.add(`another ${rc.name} has the same ${shown(x.x)}`);
      } else if (x.t === "un") {
        walk(x.x);
        if (x.op === "sum" || x.op === "len") add(x);
      } else if (x.t === "bin") {
        walk(x.l);
        walk(x.r);
      } else if (x.t !== "lit") add(x);
    };
    walk(c.x);
    return out.size ? ": " + [...out].join(", ") : "";
  }

  eval(x, rec) {
    switch (x.t) {
      case "lit": return x.v;
      case "path": return path(rec, x.names);
      case "look": {
        const r = this.get(x.table, x.key ? this.eval(x.key, rec) : null);
        return r ? path(r, x.names) : null;
      }
      case "un": {
        if (x.op === "unique") return this.unique(x.x, rec);
        const a = this.eval(x.x, rec);
        if (x.op === "not") return !truthy(a);
        if (x.op === "-") {
          const n = num(a);
          if (!n) throw err(`- ${text(a)}: not a number`);
          return n.neg();
        }
        if (!Array.isArray(a)) throw err(`${x.op} ${text(a)}: not a list`);
        if (x.op === "len") return a.length;
        if (x.op === "distinct") return a.every((y, i) => a.slice(0, i).every((z) => !eq(y, z)));
        if (x.op === "any") return a.some(truthy);
        if (x.op === "all") return a.every(truthy);
        let s = dec.int(0);
        for (const y of a) {
          const n = num(y);
          if (!n) throw err(`sum of ${text(y)}: not a number`);
          s = s.add(n);
        }
        return s;
      }
      case "bin": {
        const a = this.eval(x.l, rec);
        if (x.op === "and") return truthy(a) ? truthy(this.eval(x.r, rec)) : false;
        if (x.op === "or") return truthy(a) ? true : truthy(this.eval(x.r, rec));
        const b = this.eval(x.r, rec);
        const n = num(a), m = num(b);
        if (x.op === "+" || x.op === "-") {
          if (!n || !m) throw err(`${text(a)} ${x.op} ${text(b)}: not numbers`);
          return x.op === "+" ? n.add(m) : n.sub(m);
        }
        if (n && m) return CMP[x.op](n.cmp(m));
        if (x.op === "==") return eq(a, b);
        if (x.op === "!=") return !eq(a, b);
        let r;
        try { r = compare(a, b); } catch (e) { throw err(e.message); }
        return CMP[x.op](r);
      }
    }
    throw err("no value");
  }

  // unique: no other record of the type has the same value at the path.
  unique(p, rec) {
    const mine = path(rec, p.names);
    const me = this.keyOf(rec.type, rec);
    let dup = false;
    this.each(rec.type, (o) => {
      if (this.keyOf(rec.type, o) === me) return true;
      dup = eq(mine, path(o, p.names));
      return !dup;
    });
    return !dup;
  }
}

// path reads names along a value: a field of a record (a nested row, a
// record type's), and along a repeated row each element's, none dropped.
function path(val, names) {
  if (names.length === 0) return Array.isArray(val) ? elems(val, names) : val ?? null;
  if (Array.isArray(val)) return elems(val, names);
  if (val && val.fields) return path(val.fields[names[0]] ?? null, names.slice(1));
  return null;
}

function elems(xs, names) {
  return xs.map((el) => path(el, names)).filter((y) => y !== null);
}

// num is a number as a dec Big: an int, a ROW decimal, or a sum.
function num(v) {
  if (typeof v === "number") return dec.int(v);
  if (v instanceof row.Decimal) return dec.of(v);
  if (v instanceof dec.Big) return v;
  return null;
}

// ------------------------------------------------------------------ checks: parsing

const CHECK_NAME = /^[A-Za-z][A-Za-z0-9_]*$/;

function parseCheck(src, where, of, known, errs) {
  const i = src.indexOf(":");
  const name = i < 0 ? "" : src.slice(0, i).trim();
  if (i < 0 || !CHECK_NAME.test(name)) throw fail(`${where}: a check is Name: expression, as check Order: first <= last`);
  const body = src.slice(i + 1);
  const p = new Parser(body, [where], `${of}: ${name}`, known, errs, lexExpr);
  const c = { name, src: body.trim(), x: null, live: false, keyed: false, where };
  c.x = or(p);
  if (p.peek().k !== "") p.fail("trailing", afterHint(p));
  return c;
}

// DATED is a date or a time where a check's number would start.
const DATED = /^(\d{4}-\d\d-\d\d|\d\d?:\d\d)\b/;

// afterHint is for what follows a whole expression.
function afterHint(p) {
  const t = p.peek(), prev = p.t[p.i - 1] ?? { k: "", s: "" };
  if (prev.k === "n" && prev.s === "if" || isTok(t, "then") || isTok(t, "implies")) return "if a then b is written not a or b";
  switch (t.s) {
    case "=": return "equal is ==";
    case "&": return "and is written and";
    case "|": return "or is written or";
    case "!": return "not is written not";
    case "in": {
      const vs = choice(p, p.i + 1);
      if (prev.k === "n" && p.i > 1 && ["all", "any"].includes(p.t[p.i - 2].s)) {
        return `a list of values is a rule on the list's item: write ${prev.s}:[${itemOf(prev.s)}:str in ${vs}]`;
      }
      return prev.k === "n" ? `a list of values is a rule on the field: write ${prev.s}:str in ${vs}` : `a list of values is a rule on a field, as k:str in ${vs}`;
    }
    case "*": case "/": case "%": return "a check only adds, subtracts, sums and compares";
    case "(": case ".":
      if (prev.k === "n" && prev.s === "in" && p.i > 2 && isTok(p.t[p.i - 2], ".")) {
        return "a list of values is a rule on the field, or on a list's item: write x:str in " + choice(p, p.i);
      }
      if (prev.k === "n") return `there is no function ${prev.s}; there are sum any all len distinct unique`;
  }
  return "a check is one expression: parts are joined by and, or";
}

// valueHint is for what stands where a value should.
function valueHint(p) {
  const t = p.peek();
  if (t.s === "'" || t.s === "“" || t.s === "‘") return "a string is in double quotes: write " + quote(p.ahead(1).s);
  if (t.s === "!") return "not is written not";
  if (t.s === "=" && p.i > 0 && isTok(p.t[p.i - 1], "==")) return "equal is ==";
  if (t.s === "/") return "a pattern is a rule on a field, as k:str /[a-z]+/";
  if (t.s === "[" || t.s === "{") return "a list of values is a rule on a field, as k:str in (1 2)";
  if (t.k === "o" && CMP[t.s]) return `a comparison has a value on both sides, as a ${t.s} b`;
  return "a value is a field, a number, a string in double quotes, true, false or none";
}

// shown is an expression as a message names it.
function shown(x) {
  switch (x.t) {
    case "lit": return typeof x.v === "string" ? quote(x.v) : text(x.v);
    case "path": return x.names.join(".");
    case "look": return [`${x.table}[${x.key ? shown(x.key) : ""}]`, ...x.names].join(".");
    case "un": return x.x.t === "bin" ? `${x.op} (${shown(x.x)})` : `${x.op} ${shown(x.x)}`;
  }
  return `${shown(x.l)} ${x.op} ${shown(x.r)}`;
}

// fieldOf is the field of an x?, or p itself.
const fieldOf = (p) => (p.alts?.length === 2 && p.alts[0].length === 1 && !p.alts[1][0].typ ? p.alts[0][0] : p);

// fieldType is the type of a record's field that stands in no group, or null.
function fieldType(r, n) {
  for (const p of r.pos) {
    const f = fieldOf(p);
    if (!f.alts && f.name === n) return f.typ;
  }
  return null;
}

function or(p) {
  let l = and(p);
  while (p.is("or")) { p.next(); l = { t: "bin", op: "or", l, r: and(p) }; }
  return l;
}

function and(p) {
  let l = not(p);
  while (p.is("and")) { p.next(); l = { t: "bin", op: "and", l, r: not(p) }; }
  return l;
}

function not(p) {
  if (p.is("not")) { p.next(); return { t: "un", op: "not", x: not(p) }; }
  const l = sum(p);
  const t = p.peek();
  if (t.k === "o" && CMP[t.s]) { p.next(); return { t: "bin", op: t.s, l, r: sum(p) }; }
  return l;
}

function sum(p) {
  let l = unary(p);
  while (p.is("+") || p.is("-")) { const op = p.next().s; l = { t: "bin", op, l, r: unary(p) }; }
  return l;
}

function unary(p) {
  const t = p.peek();
  if (p.is("-")) { p.next(); return { t: "un", op: "-", x: unary(p) }; }
  if (t.k === "n" && FUNCS.has(t.s)) { p.next(); return { t: "un", op: t.s, x: unary(p) }; }
  if (p.is("(")) { p.next(); const x = or(p); p.expect(")", "a ( is not closed"); return x; }
  if (t.k === "n" && (t.s === "none" || t.s === "true" || t.s === "false")) {
    p.next();
    return { t: "lit", v: { none: null, true: true, false: false }[t.s] };
  }
  if (t.k === "n") {
    const n = p.name("a name", "");
    let names = [];
    let look = null;
    if (p.is("[")) {
      p.next();
      look = { t: "look", table: n, key: null, names: [] };
      if (!p.is("]")) look.key = or(p);
      p.expect("]", "a record is read by its key, as item[id].kind");
    } else names = [n];
    while (p.is(".")) { p.next(); names.push(p.name("a field's name", "")); }
    if (look) { look.names = names; return look; }
    return { t: "path", names };
  }
  if (t.k === "s") {
    p.next();
    try { return { t: "lit", v: row.parseValue("str", t.s) }; } catch (e) { p.fail(e.message); }
  }
  if (t.k === "l" && DATED.test(p.src.slice(t.i))) {
    p.fail("a check has no dates or times written out", "one is a rule on the field, as day:date >= 2027-01-31, and a check compares fields");
  }
  if (t.k === "l" && t.s[0] >= "0" && t.s[0] <= "9") {
    p.next();
    try { return { t: "lit", v: row.parseValue(t.s.includes(".") ? "dec" : "int", t.s) }; } catch (e) { p.fail(e.message); }
  }
  p.fail("want a value", valueHint(p));
}
