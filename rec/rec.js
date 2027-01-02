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
const lex = (src) => lexer(src, true);
const lexExpr = (src) => lexer(src, false);

function lexer(src, patterns) {
  const out = [];
  let keys = false;
  const sp = (c) => c === " " || c === "\t" || c === "\n" || c === "\r";
  // after: a space came before the token; a type's arguments, money(cur), have none
  let spaced = false;
  const push = (t) => { t.after = spaced; spaced = false; out.push(t); };
  for (let i = 0; i < src.length;) {
    const c = src[i];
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
      while (j < src.length && src[j] !== c) { if (src[j] === "\\") j++; j++; }
      if (j >= src.length) throw fail("unterminated " + c);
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
    push({ k: "o", s: c });
    i++;
  }
  out.push({ k: "", s: "" });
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

class Parser {
  constructor(t, where) { this.t = t; this.i = 0; this.where = where; }
  peek() { return this.t[this.i]; }
  next() { return this.t[this.i++]; }
  is(s) { const t = this.peek(); return (t.k === "o" || t.k === "n") && t.s === s; }
  fail(msg) {
    const at = this.peek().k === "" ? "the end" : quote(this.peek().s);
    throw fail(`${this.where}: ${msg}, at ${at}`);
  }
  expect(s) { if (!this.is(s)) this.fail("want " + s); this.i++; }
  name() {
    const t = this.next();
    if (t.k !== "n") { this.i--; this.fail("want a name"); }
    return t.s;
  }
  hasEquals() { return this.t.some((t) => t.k === "o" && t.s === "="); }

  key(s) {
    const i = s.indexOf("{");
    if (i < 0) return { prefix: s, hole: "", typ: null };
    if (!s.endsWith("}") || s.split("{").length !== 2) this.fail("a key has at most one hole, at its end");
    const k = { prefix: s.slice(0, i), hole: "", typ: null };
    const hole = s.slice(i + 1, -1);
    const c = hole.indexOf(":");
    if (c >= 0) {
      k.hole = hole.slice(0, c);
      k.typ = new Parser(lex(hole.slice(c + 1)), this.where).typ();
    } else k.hole = hole;
    return k;
  }

  fields(stop) {
    const ps = [];
    while (!stop()) {
      if (this.peek().k === "") this.fail("unterminated fields");
      ps.push(this.field());
    }
    return ps;
  }

  field() {
    if (this.is("(")) {
      this.next();
      const g = { name: "", typ: null, alts: [] };
      for (;;) {
        if (this.is("none")) { this.next(); g.alts.push(noneAlt()); }
        else g.alts.push(this.fields(() => this.is("|") || this.is(")")));
        if (this.is(")")) { this.next(); break; }
        this.expect("|");
      }
      if (this.is("?")) { this.next(); g.alts.push(noneAlt()); }
      return g;
    }
    const f = { name: this.name(), typ: null, alts: null };
    if (this.is(":")) { this.next(); f.typ = this.typ(); }
    else f.typ = named(f.name);
    if (this.is("?")) { this.next(); return { name: "", typ: null, alts: [[f], noneAlt()] }; }
    return f;
  }

  typ() {
    let t;
    if (this.is("{")) {
      this.next();
      t = newTyp({ row: this.fields(() => this.is("}")) });
      this.next();
    } else if (this.is("[")) {
      this.next();
      t = newTyp({ list: this.fields(() => this.is("]")) });
      this.next();
    } else if (this.is("(")) {
      this.next();
      t = newTyp({ union: [] });
      for (;;) {
        t.union.push(this.typ());
        if (this.is(")")) { this.next(); break; }
        this.expect("|");
      }
    } else {
      t = named(this.name());
      if (t.ref && this.is("(") && !this.peek().after) { // money(cur); "person (" is a group after it
        this.next();
        while (!this.is(")")) {
          t.args.push(this.name());
          if (this.is(",")) this.next();
        }
        this.next();
      }
    }
    for (;;) {
      const tk = this.peek();
      if (tk.k === "p") {
        this.next();
        t.cons.push({ pat: this.pattern(tk.s), src: tk.s });
      } else if (tk.k === "o" && CMP[tk.s] && tk.s !== "==") {
        this.next();
        t.cons.push({ op: tk.s, lit: this.next().s });
      } else if (this.is("len") || this.is("bytes")) {
        const w = this.next().s;
        const op = this.next();
        if (op.k !== "o" || !CMP[op.s] || op.s === "!=" || op.s === "==") this.fail(`${w} takes >, >=, < or <=`);
        t.cons.push({ count: true, bytes: w === "bytes", op: op.s, lit: this.next().s });
      } else if (this.is("scale")) {
        this.next();
        const c = { isScale: true, scale: "", table: "", key: "", field: "" };
        if (this.peek().k === "l") c.scale = this.next().s;
        else {
          c.table = this.name();
          this.expect("[");
          c.key = this.name();
          this.expect("]");
          this.expect(".");
          c.field = this.name();
        }
        t.cons.push(c);
      } else if (this.is("in")) {
        this.next();
        const c = { isIn: true, elems: [] };
        if (this.is("(")) {
          this.next();
          while (!this.is(")")) c.elems.push(this.elem());
          this.next();
        } else c.elems.push(this.elem());
        t.cons.push(c);
      } else return t;
    }
  }

  elem() {
    const t = this.next();
    if (t.k === "n") {
      const e = { table: t.s, field: "", lit: "" };
      if (this.is("[")) this.fail(`a domain is every record's value: ${t.s} or ${t.s}.f; ${t.s}[k] is one record, in a check`);
      if (this.is(".")) { this.next(); e.field = this.name(); }
      return e;
    }
    if (t.k === "l" || t.k === "s") return { table: "", field: "", lit: t.s };
    this.i--;
    this.fail("want a reference or a literal");
  }

  pattern(s) {
    for (const bad of ["(?=", "(?!", "(?<", "\\p", "\\P", "\\b", "\\B", "\\s", "\\S", "[[:", "\\x{"]) {
      if (s.includes(bad)) this.fail(`pattern /${s}/ uses ${bad}, which Go and JavaScript read apart`);
    }
    if (/\\u(?:[^{]|$)/.test(s)) this.fail(`pattern /${s}/ uses \\u without braces, which Go and JavaScript read apart`);
    const q = s.indexOf("(?");
    if (q >= 0 && !s.startsWith("(?:", q)) this.fail(`pattern /${s}/ uses (?, which Go and JavaScript read apart`);
    if (/\\[1-9]/.test(s)) this.fail(`pattern /${s}/ has a backreference`);
    try { return new RegExp("^(?:" + s + ")$", "su"); } catch (e) { this.fail(`pattern /${s}/: ${e.message}`); }
  }
}

const noneAlt = () => [{ name: "", typ: null, alts: null }];
const newTyp = (o) => ({ base: "", ref: "", args: [], row: null, list: null, union: null, cons: [], ...o });
const named = (n) => (BASES.has(n) ? newTyp({ base: n }) : newTyp({ ref: n }));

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

function parseSchema(files) {
  const s = new Schema();
  const ss = [];
  for (const f of files) {
    let begun = false;
    f.text.split("\n").forEach((raw, n) => {
      const where = `${f.name}:${n + 1}`;
      const l = stripComment(raw);
      const t = l.trim();
      if (t === "") return;
      if (l[0] !== " " && l[0] !== "\t") { ss.push({ head: l, where, rows: [], checks: [], cwhere: [] }); begun = true; return; }
      if (!begun) throw fail(where + ": an indented line before any statement");
      const st = ss[ss.length - 1];
      if (t === "-" || t.startsWith("- ")) st.rows.push(splitCells(t.slice(1)));
      else if (t.startsWith("check ")) { st.checks.push(t.slice(6)); st.cwhere.push(where); }
      else st.head += "\n" + l;
    });
  }
  for (const st of ss) {
    const p = new Parser(lex(st.head), st.where);
    const n = p.name();
    if (p.hasEquals()) {
      const d = { params: [], typ: null, where: st.where };
      if (p.is("(")) {
        p.next();
        while (!p.is(")")) {
          d.params.push(p.name());
          if (p.is(",")) p.next();
        }
        p.next();
      }
      p.expect("=");
      d.typ = p.typ();
      if (st.rows.length || st.checks.length) p.fail("a named type has no rows or checks");
      if (s.defs.has(n) || s.recs.has(n)) p.fail(n + " twice");
      s.defs.set(n, d);
    } else {
      const r = { name: n, where: st.where, pos: null, keys: [], hold: "", rows: st.rows, own: new Set(), fields: new Set(), checks: [] };
      r.pos = p.fields(() => p.is("at"));
      p.expect("at");
      for (;;) {
        const t = p.next();
        if (t.k !== "k") { p.i--; p.fail("want a key"); }
        r.keys.push(p.key(t.s));
        if (!p.is("|")) break;
        p.next();
      }
      if (p.is("once") || p.is("rows")) r.hold = p.next().s;
      st.checks.forEach((c, i) => r.checks.push(parseCheck(c, st.cwhere[i])));
      if (s.defs.has(n) || s.recs.has(n)) p.fail(n + " twice");
      s.recs.set(n, r);
      s.order.push(n);
    }
    if (p.peek().k !== "") p.fail("trailing");
  }
  s.lint();
  s.loadRows();
  return s;
}

// ------------------------------------------------------------------ the schema

export class Schema {
  constructor() {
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

  // loadRows reads each record type's rows, as stored rows under their keys:
  // plain fields of base types only, each key once.
  loadRows() {
    for (const name of this.order) {
      const rc = this.recs.get(name);
      const bad = (m) => fail(`${rc.where}: ${name}: ${m}`);
      if (rc.hold === "rows" && rc.rows.length === 0) throw bad("held as rows, it has no row");
      const seen = new Set();
      for (const cells of rc.rows) {
        const shown = `[${cells.join(" ")}]`;
        if (cells.length !== rc.pos.length) throw bad(`row ${shown}: ${cells.length} cells for ${rc.pos.length} fields`);
        const items = [name];
        let k = rc.keys[0].prefix;
        rc.pos.forEach((p, i) => {
          const term = p.alts ? null : this.flatten(p.typ, null)[0];
          if (!term || !term.base) throw bad("a record with rows has plain fields of base types only");
          if (!cells[i].startsWith('"') && cells[i].includes('"')) throw bad(`row ${shown}: a bare cell holds no quote`);
          let v;
          try { v = literal(term.base, cells[i]); } catch (e) { throw bad(`row ${shown}: ${e.message}`); }
          items.push(v);
          if (p.name === rc.keys[0].hole) k += text(v);
        });
        if (seen.has(k)) throw bad(`two rows under ${k}`);
        seen.add(k);
        let r;
        try { r = this.decode(k, items, null, false); } catch (e) { throw bad(`row ${shown}: ${e.message}`); }
        if (!this.rowsOf.has(name)) this.rowsOf.set(name, []);
        this.rowsOf.get(name).push({ key: k, rec: r });
      }
    }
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

  // Every named type is checked as it is written, used or not, its
  // parameters standing for the fields a use will give them; then every
  // record type.
  lint() {
    const placed = (where, f) => {
      try {
        f();
      } catch (e) {
        // an error names its statement's file and line, or a check's own
        if (e instanceof Fail && !/^\S+:\d+: /.test(e.message)) throw fail(`${where}: ${e.message}`);
        throw e;
      }
    };
    for (const [name, d] of this.defs) placed(d.where, () => this.lintType(d.typ, null, [new Set(d.params)], name));
    for (const name of this.order) {
      const r = this.recs.get(name);
      placed(r.where, () => this.lintRec(r));
    }
    for (const name of this.order) {
      const r = this.recs.get(name);
      placed(r.where, () => this.lintDepth(r));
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

  lintRec(r) {
    collect(r.pos, r.own);
    collect(r.pos, r.fields);
    this.lintPos(r.pos, [new Set()], r.name);
    r.keys.forEach((a, i) => {
      r.keys.forEach((b, j) => {
        if (i !== j && a.prefix.startsWith(b.prefix)) throw fail(`${r.name}: key ${a.prefix}... overlaps ${b.prefix}...`);
      });
      if (!a.hole) return;
      let t = a.typ;
      if (!t && !r.own.has(a.hole)) {
        if (!this.defs.has(a.hole) && !BASES.has(a.hole)) throw fail(`${r.name}: the hole {${a.hole}} names no field and no type`);
        t = named(a.hole);
      }
      if (t) {
        if (!this.flatten(t, null)[0].base) throw fail(`${r.name}: the hole {${a.hole}} is of a base type, as a key's text is read`);
        this.lintType(t, null, [new Set()], r.name + " key " + a.hole);
      }
      r.fields.add(a.hole); // a field the key declares, or the record's own
    });
    for (const c of r.checks) this.lintCheck(r, c);
  }

  lintPos(ps, scope, at) {
    const cur = scope[scope.length - 1];
    for (const p of ps) {
      if (!p.alts) {
        if (p.typ) {
          this.lintType(p.typ, null, scope, at + "." + p.name);
          cur.add(p.name);
        }
        continue;
      }
      const kinds = new Set();
      const names = new Set();
      for (const a of p.alts) {
        if (a[0].alts) throw fail(`${at}: an alternative starts with a group or an optional field`);
        for (const k of this.firstKinds(a)) {
          if (kinds.has(k) || (k === "row" && [...kinds].some((x) => x.startsWith("row:"))) || (k.startsWith("row:") && kinds.has("row"))) {
            throw fail(`${at}: two alternatives start with a ${k}`);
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
      if (!seen(a) && !(bind && bind.get(a))) throw fail(`${at}: ${a} names no field before it`);
    }
    const d0 = this.defs.get(t.ref);
    if (d0 && t.args.length !== d0.params.length) throw fail(`${at}: ${t.ref} takes ${plural(d0.params.length, "argument")}`);
    if (t.ref && !d0 && !this.recs.has(t.ref)) throw fail(`${at}: no type ${t.ref}`);
    const [term] = this.flatten(t, bind);
    const kind = term.base || "row";
    const lit = (base, l) => {
      try { literal(base, l); } catch { throw fail(`${at}: ${l} is not ${article(base)}`); }
    };
    for (const c of t.cons) {
      if (c.pat) {
        if (term.base !== "str") throw fail(`${at}: a pattern matches a str, not ${article(kind)}`);
      } else if (c.bytes) {
        if (term.base !== "str" && term.base !== "bin") throw fail(`${at}: bytes counts a str's or a bin's bytes, not ${article(kind)}'s`);
        lit("int", c.lit);
      } else if (c.count) {
        if (!term.row && !term.list) throw fail(`${at}: len counts a row's items, not ${article(kind)}'s`);
        lit("int", c.lit);
      } else if (c.op) {
        if (!term.base) throw fail(`${at}: ${c.op} compares values, not ${article(kind)}`);
        lit(term.base, c.lit);
      } else if (c.isScale) {
        if (term.base !== "dec") throw fail(`${at}: scale is a dec's, not ${article(kind)}'s`);
        if (c.scale && !(/^[0-9]+$/.test(c.scale) && +c.scale <= 15)) throw fail(`${at}: scale ${c.scale} is not 0 to 15`);
      } else if (c.isIn) {
        for (const e of c.elems) if (!e.table) lit(term.base, e.lit);
      }
      if (c.isScale && c.table) {
        let k = c.key;
        if (bind && bind.has(k)) k = bind.get(k);
        if (!seen(k)) throw fail(`${at}: scale looks up ${k}, which names no field before it`);
        if (!this.immutable(c.table)) throw fail(`${at}: scale looks up ${c.table}, which can change; a scale reads a record held once`);
      }
      for (const e of c.elems ?? []) {
        if (e.table && !this.recs.has(e.table)) throw fail(`${at}: in ${e.table}, which is no record type`);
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

  lintCheck(r, c) {
    const walk = (x) => {
      switch (x.t) {
        case "un":
          if (x.op === "unique") {
            c.live = true;
            if (x.x.t !== "path") throw fail(`${c.where}: unique takes a field`);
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
            break;
          }
          if (this.recs.has(n)) throw fail(`${c.where}: ${n} is no field of ${r.name}; a record is ${n}[key], or ${n}[] for one under a key with no hole`);
          throw fail(`${c.where}: ${n} is no field of ${r.name}`);
        }
        case "look": {
          const t = this.recs.get(x.table);
          if (!t) throw fail(`${c.where}: ${x.table}[...] reads no record type`);
          if (!x.key && t.keys[0].hole) throw fail(`${c.where}: ${x.table}[] names no one record: ${x.table} has a record per key`);
          if (x.key && !t.keys[0].hole) throw fail(`${c.where}: ${x.table} has one record, ${x.table}[]; it takes no key`);
          if (!this.immutable(x.table)) c.live = true;
          if (x.key) walk(x.key);
          break;
        }
      }
    };
    walk(c.x);
  }
}

// ROW's four levels (ROW.t), the record itself the first.
const MAX_LEVELS = 4;

const article = (w) => ("aeiou".includes(w[0]) ? "an " : "a ") + w;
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
  try { return row.formatValue(v); } catch { return String(v); }
}

// eq: two values that are not rows are the same; numbers by value, across
// scales (1.0 is 1.00).
function eq(a, b) {
  try { return compare(a, b) === 0; } catch { /* not of one ordered kind */ }
  if (a === null || typeof a === "boolean") return a === b;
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
      if (typeof item !== "string" || !c.pat.test(item)) throw err(`${quote(text(item))} does not match /${c.src}/`);
    } else if (c.count) {
      // a row's items, a str's UTF-8 bytes, a bin's bytes
      const got = typeof item === "string" ? te.encode(item).length : item.length;
      const what = Array.isArray(item) ? "items" : "bytes";
      if (!CMP[c.op](compare(got, parseInt(c.lit, 10)))) throw err(`${got} ${what}, not ${c.op} ${c.lit}`);
    } else if (c.op) {
      const lit = literal(base, c.lit);
      let r;
      try { r = compare(item, lit); } catch (e) { throw err(e.message); }
      if (!CMP[c.op](r)) throw err(`${text(item)} is not ${c.op} ${c.lit}`);
    } else if (c.isScale) {
      const n = this.scaleOf(bc, sc);
      if (!(item instanceof row.Decimal) || item.scale !== n) throw err(`${text(item)} is not at scale ${n}`);
    } else if (c.isIn) {
      if (!live && c.elems.some((e) => e.table && !this.s.immutable(e.table))) return;
      const names = [];
      for (const e of c.elems) {
        if (!e.table) {
          if (eq(literal(base, e.lit), item)) return; // lint read the literal
          names.push(e.lit);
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
      throw err(`${text(item)} is not in ${names.join(" ")}`);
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
      let val;
      try { val = literal(this.s.flatten(t, null)[0].base, hv); } catch (e) { throw err(`${rc.name} key ${k.hole}: ${e.message}`); }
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
    if (!truthy(got)) throw refuse(`${rc.name}: ${c.name} (${c.src})`);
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

function parseCheck(src, where) {
  const i = src.indexOf(":");
  const name = i < 0 ? "" : src.slice(0, i).trim();
  if (i < 0 || !CHECK_NAME.test(name)) throw fail(`${where}: a check is Name: expression`);
  const body = src.slice(i + 1);
  const p = new Parser(lexExpr(body), where);
  const c = { name, src: body.trim(), x: null, live: false, keyed: false, where };
  c.x = or(p);
  if (p.peek().k !== "") p.fail("trailing");
  return c;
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
  if (p.is("(")) { p.next(); const x = or(p); p.expect(")"); return x; }
  if (t.k === "n" && (t.s === "none" || t.s === "true" || t.s === "false")) {
    p.next();
    return { t: "lit", v: { none: null, true: true, false: false }[t.s] };
  }
  if (t.k === "n") {
    const n = p.name();
    let names = [];
    let look = null;
    if (p.is("[")) {
      p.next();
      look = { t: "look", table: n, key: null, names: [] };
      if (!p.is("]")) look.key = or(p);
      p.expect("]");
    } else names = [n];
    while (p.is(".")) { p.next(); names.push(p.name()); }
    if (look) { look.names = names; return look; }
    return { t: "path", names };
  }
  if (t.k === "s") {
    p.next();
    try { return { t: "lit", v: row.parseValue("str", t.s) }; } catch (e) { p.fail(e.message); }
  }
  if (t.k === "l" && t.s[0] >= "0" && t.s[0] <= "9") {
    p.next();
    try { return { t: "lit", v: row.parseValue(t.s.includes(".") ? "dec" : "int", t.s) }; } catch (e) { p.fail(e.message); }
  }
  p.fail("want a value");
}
