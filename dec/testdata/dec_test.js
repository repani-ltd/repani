// Runs dec.js against Go's answers (cases.json, written by js_test.go).
import { Decimal } from "/row.js";
import { of } from "/dec.js";

const answer = (f) => {
  let b;
  try { b = f(); } catch (e) { return "error: " + e.message; }
  try { return b.text() + " | " + of(b.decimal()).text(); } catch (e) { return b.text() + " | " + e.message; }
};

export async function run() {
  const cases = await (await fetch("/cases.json")).json();
  const fails = [];
  for (const c of cases) {
    const a = of(new Decimal(c.a[0], c.a[1])), b = of(new Decimal(c.b[0], c.b[1]));
    let got;
    switch (c.op) {
      case "add": got = answer(() => a.add(b)); break;
      case "sub": got = answer(() => a.sub(b)); break;
      case "mul": got = answer(() => a.mul(b)); break;
      case "cmp": got = String(a.cmp(b)); break;
      case "div": got = answer(() => a.div(b, c.s)); break;
      case "round": got = answer(() => a.round(c.s)); break;
    }
    if (got !== c.want) fails.push(`${c.op} ${JSON.stringify(c.a)} ${JSON.stringify(c.b)} ${c.s}: ${got}, want ${c.want}`);
  }
  return { fails, count: cases.length };
}
