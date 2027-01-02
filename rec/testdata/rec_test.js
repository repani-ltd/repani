// Runs rec.js against Go's answers (cases.json, written by js_test.go):
// every decode must give Go's error, or encode back to Go's bytes; every
// file Go refuses, rec.js refuses with the same words.
import * as row from "/row.js";
import { parse } from "/rec.js";

const hex = (b) => Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");

// state is a stream for decode: records by type, found by their key field.
function state(st, keyField) {
  if (!st) return null;
  const recs = {};
  for (const [t, rs] of Object.entries(st)) recs[t] = rs.map((f) => ({ type: t, fields: f }));
  return {
    get(t, k) {
      for (const r of recs[t] ?? []) if (k === null || r.fields[keyField[t]] === k) return r;
      return null;
    },
    each(t, f) {
      for (const r of recs[t] ?? []) if (!f(r)) return;
    },
  };
}

export async function run() {
  const c = await (await fetch("/cases.json")).json();
  const fails = [];
  const check = (ok, msg) => { if (!ok) fails.push(msg); };
  const schemas = {};
  for (const [name, files] of Object.entries(c.schemas)) schemas[name] = parse(files);

  const trip = schemas.trip;
  check(trip.types().join(" ") === c.types.join(" "), `types ${trip.types().join(" ")}, want ${c.types.join(" ")}`);
  check(trip.rows("iso").length === c.isoRows, `${trip.rows("iso").length} iso rows, want ${c.isoRows}`);

  const unhex = (h) => Uint8Array.from(h.match(/../g) ?? [], (x) => parseInt(x, 16));
  for (const d of c.decode) {
    const s = schemas[d.schema];
    const st = d.bodies ? s.state(d.bodies.map((b) => ({ key: b.key, body: unhex(b.hex) }))) : state(d.state, c.keyField);
    let got = "", why = "", rec = null;
    try { rec = s.decode(d.key, row.parse(d.row), st, d.live); } catch (e) { got = e.message; why = e.check ?? ""; }
    check(got === d.want, `${d.what}: ${JSON.stringify(got)}, want ${JSON.stringify(d.want)}`);
    check(why === d.check, `${d.what}: refused by check ${JSON.stringify(why)}, want ${JSON.stringify(d.check)}`);
    if (rec && d.hex) {
      let h = "";
      try { h = hex(row.encode(s.encode(rec, st))); } catch (e) { h = "error: " + e.message; }
      check(h === d.hex, `${d.what}: encodes to ${h}, want ${d.hex}`);
    }
    if (rec && d.key) {
      let k = "";
      try { k = s.keyOf(rec); } catch (e) { k = e.message; }
      check(k === d.keyOf, `${d.what}: keyOf ${JSON.stringify(k)}, want ${JSON.stringify(d.keyOf)}`);
    }
  }
  for (const v of c.valid) {
    const got = schemas[v.schema].valid(v.type, row.parse(v.row)[0])?.message ?? "";
    check(got === v.want, `valid ${v.type} ${v.row}: ${JSON.stringify(got)}, want ${JSON.stringify(v.want)}`);
  }
  for (const p of c.parse) {
    let got = "";
    try { parse(p.files); } catch (e) { got = e.message; }
    check(got === p.want, `parse ${JSON.stringify(p.files)}: ${JSON.stringify(got)}, want ${JSON.stringify(p.want)}`);
  }
  return { fails, count: c.decode.length + c.parse.length + c.valid.length + 2 };
}
