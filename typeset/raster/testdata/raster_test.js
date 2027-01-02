// Runs raster.js against vectors.json, and gives {fails, count}.
import { Reader, html, shown } from "/raster.js";

const bytes = (hex) => new Uint8Array((hex.match(/../g) ?? []).map((x) => parseInt(x, 16)));

// columns says what a board shows, as vectors.json does (RASTER.t, The tests).
function columns(b) {
  return b && {
    height: b.rows.length, width: b.width, language: b.language, as_of: b.asOf, valid_for: b.validFor,
    rows: b.rows.map((r) => {
      if (r.role === 5) return { role: 5 };
      const out = { role: r.role, text: "", fg: "", ground: "", bold: "", links: [] };
      for (const s of shown(b, r)) {
        const n = s.text.length, at = out.text.length;
        out.text += s.text;
        out.fg += String(s.fg).repeat(n);
        out.ground += String(s.ground).repeat(n);
        out.bold += (s.bold ? "b" : ".").repeat(n);
        if (s.target) out.links.push([at, at + n, s.target]);
      }
      return out;
    }),
  };
}

// plain is a value with its keys in one order, to compare.
const plain = (v) => JSON.stringify(v, (_, x) => x && typeof x === "object" && !Array.isArray(x)
  ? Object.fromEntries(Object.entries(x).sort(([a], [b]) => a < b ? -1 : 1)) : x);

export async function run() {
  const { read, write } = await (await fetch("/vectors.json")).json();
  const fails = [];
  for (const c of read) {
    const r = new Reader(), refused = [];
    c.inputs.forEach((x, i) => {
      const before = plain(r.board);
      try { r.read(bytes(x)); } catch {
        refused.push(i);
        if (plain(r.board) !== before) fails.push(`${c.name}: a refused input changed the board`);
      }
    });
    if (plain(refused) !== plain(c.refused ?? [])) fails.push(`${c.name}: refused ${refused}, want ${c.refused}`);
    if (plain(columns(r.board)) !== plain(c.shown)) fails.push(`${c.name}: shown\n${plain(columns(r.board))}\nwant\n${plain(c.shown)}`);
    // Whatever a board holds, the browser shows the same text in as many rows.
    if (!r.board) continue;
    const at = document.createElement("div");
    at.innerHTML = html(r.board, (to) => "#" + to);
    const want = c.shown.rows.map((x) => x.role === 5 ? "" : x.text), got = [...at.firstChild.children].map((x) => x.textContent);
    if (plain(got) !== plain(want)) fails.push(`${c.name}: the HTML says ${plain(got)}, want ${plain(want)}`);
    const links = c.shown.rows.flatMap((x) => (x.links ?? []).map((l) => "#" + l[2]));
    const there = [...at.querySelectorAll("a")].map((x) => x.getAttribute("href"));
    if (plain(there) !== plain(links)) fails.push(`${c.name}: the HTML links to ${there}, want ${links}`);
  }
  for (const c of write.filter((x) => x.hex)) { // what a writer sends, a reader takes
    try { new Reader().read(bytes(c.hex)); } catch (e) { fails.push(`${c.name}: ${e.message}`); }
  }
  return { fails, count: read.length };
}

// example is the HTML of RASTER.t's own example.
export function example(hex) {
  const r = new Reader();
  r.read(bytes(hex));
  return html(r.board, (to) => to === "903" ? "#903" : "");
}
