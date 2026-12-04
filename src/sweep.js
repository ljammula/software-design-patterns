// Pure logic of the "Try the numbers" grid: the recorded sweep rows, the reader's marked cells, and the score. A row is
// {values, cases, correct, completed} as `go run ./cmd/compare` writes it; the sweep's `total` (N) says when the two
// swept counts overlap. A cell is "never stale" when no case returned a stale value; the invariant holds trivially in a
// case whose read never finished, so the cell also shows how many cases finished.

const GRID_PARAMS = 2;

export function cellKey(values) {
  return values.join(",");
}

export function stale(row) {
  return row.cases - row.correct;
}

export function neverStale(row) {
  return stale(row) === 0;
}

export function cellWord(row) {
  return neverStale(row) ? "never stale" : "sometimes stale";
}

// More than half of the cases did not finish.
export function oftenUnavailable(row) {
  return row.completed * 2 < row.cases;
}

// True when the two swept counts sum to more than the total, so every read set meets every write set.
export function overlapGuaranteed(values, total) {
  return values[0] + values[1] > total;
}

// The facts shown in a cell, one line each.
export function cellFacts(row, total) {
  const lines = ["stale reads: " + stale(row), "finished: " + row.completed + " of " + row.cases];
  if (total) lines.push(overlapGuaranteed(row.values, total) ? "overlap: guaranteed" : "overlap: no guarantee");
  if (oftenUnavailable(row)) lines.push("often unavailable");
  return lines;
}

// The recorded sweep as a grid: first parameter down the side, second across the top. Null unless it has exactly two
// parameters and a row for every pair.
export function grid(sweep) {
  if (!sweep || !Array.isArray(sweep.params) || sweep.params.length !== GRID_PARAMS) return null;
  const [down, across] = sweep.params;
  const byKey = new Map(sweep.rows.map((row) => [cellKey(row.values), row]));
  const cells = down.values.map((d) => across.values.map((a) => byKey.get(cellKey([d, a])) || null));
  if (cells.some((line) => line.some((cell) => cell === null))) return null;
  return { down: down.name, across: across.name, downValues: down.values, acrossValues: across.values, cells };
}

// Score the marks: `marked` lists the keys of the cells the reader expects never to return a stale value. A cell is
// right when the mark agrees with the recorded result. Marks of cells that do not exist are ignored.
export function score(sweep, marked) {
  const chosen = new Set(marked);
  const cells = sweep.rows.map((row) => {
    const key = cellKey(row.values);
    return { key, marked: chosen.has(key), clean: neverStale(row), right: chosen.has(key) === neverStale(row) };
  });
  return { right: cells.filter((c) => c.right).length, total: cells.length, cells };
}

export function scoreLine(result) {
  return "You marked " + result.right + " of " + result.total + " right.";
}

// What a checked cell says about the reader's mark; no other wording.
export function verdictText(cell) {
  const what = cell.marked ? "You marked it: " : "You left it unmarked: ";
  return what + (cell.right ? "right" : "not this time");
}

function names(rows, down, across) {
  const label = (r) => down + "=" + r.values[0] + ", " + across + "=" + r.values[1];
  return rows.map(label).join("; ");
}

// One sentence on each surprise the recorded rows hold, named from the data: a setting with no guarantee that still
// looks clean, and a guaranteed setting that is often unavailable. Empty when the rows hold neither.
export function surprises(sweep) {
  const g = grid(sweep);
  if (!g || !sweep.total) return "";
  const rows = sweep.rows;
  const clean = rows.filter((r) => neverStale(r) && !overlapGuaranteed(r.values, sweep.total));
  const slow = rows.filter((r) => overlapGuaranteed(r.values, sweep.total) && oftenUnavailable(r));
  const parts = [];
  if (clean.length) {
    parts.push("A setting with no overlap guarantee can still look clean in a sample, " +
      "because the unlucky schedule was not drawn (" + names(clean, g.down, g.across) + " here).");
  }
  if (slow.length) {
    parts.push("A guaranteed setting can be often unavailable, " +
      "because it waits for more replicas than a fault leaves reachable (" + names(slow, g.down, g.across) + " here).");
  }
  return parts.join(" ");
}
