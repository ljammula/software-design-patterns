// Pure pattern search: no DOM. Works as an ES module under node;
// build.py turns it into a classic script (window.Search) for file:// pages.

function text(value) {
  return typeof value === "string" ? value.toLowerCase() : "";
}

function textList(value) {
  return Array.isArray(value) ? value.map(text).filter(Boolean) : [];
}

function fields(unit) {
  const id = text(unit.id);
  return {
    title: text(unit.title),
    names: textList(unit.aliases).concat([id, id.replace(/_/g, " ")]),
    canonical: text(unit.canonical),
    summary: text(unit.summary),
    rest: [text(unit.problem), text(unit.use_when)],
  };
}

// Best single score of one token on one unit; 0 means no match.
function tokenScore(token, f) {
  if (f.title.startsWith(token)) return 10;  // a title beats an alias ("plan": Planning over plan-then-execute)
  if (f.names.some((n) => n.startsWith(token))) return 8;
  if (f.title.includes(token) || f.names.some((n) => n.includes(token)) || f.canonical.includes(token)) return 4;
  if (f.summary.includes(token)) return 2;
  if (f.rest.some((s) => s.includes(token))) return 1;
  return 0;
}

function unitScore(tokens, unit) {
  const f = fields(unit);
  let total = 0;
  for (const token of tokens) {
    const s = tokenScore(token, f);
    if (s === 0) return 0;
    total += s;
  }
  return total;
}

// Unit ids matching every whitespace-separated token, best first; ties keep input order.
export function rank(query, units) {
  const tokens = text(query).split(/\s+/).filter(Boolean);
  if (tokens.length === 0) return units.map((u) => u.id);
  return units
    .map((unit, i) => ({ id: unit.id, i, score: unitScore(tokens, unit) }))
    .filter((r) => r.score > 0)
    .sort((a, b) => b.score - a.score || a.i - b.i)
    .map((r) => r.id);
}

export function statusText(shown, total, topTitle) {
  if (shown === 0) return "No pattern matches";
  if (shown === total) return total + " patterns";
  return shown + " of " + total + " patterns; top match: " + topTitle;
}

// The line under the search box naming the planned (not yet written) patterns that match; empty when none do.
export function plannedLine(titles) {
  if (titles.length === 0) return "";
  return "Planned, not written yet: " + titles.join(", ");
}
