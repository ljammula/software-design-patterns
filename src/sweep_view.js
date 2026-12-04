// Page code, "Try the numbers": swaps the static sweep table of step 4 for a grid the reader marks. The reader ticks the
// cells they expect to be always correct and presses "Check"; each cell then shows its recorded result. Nothing is
// stored. Without scripts the static table stays and shows the same results.
(function () {
  "use strict";
  var S = window.SDP;
  var h = S.h;

  function markBox(id, label) {
    var box = h("input", { type: "checkbox", id: id });
    return { box: box, label: h("label", { for: id, class: "sweep-mark" }, box, " " + label) };
  }

  function buildCell(pid, g, d, a, row) {
    var key = Sweep.cellKey(row.values);
    var mark = markBox("sw-" + pid + "-" + key.split(",").join("-"), g.down + "=" + d + ", " + g.across + "=" + a);
    var result = h("div", { class: "sweep-result", hidden: "" });
    var cell = h("td", { "data-key": key }, mark.label, result);
    return { key: key, row: row, cell: cell, box: mark.box, result: result };
  }

  function buildBody(pid, g) {
    var cells = [];
    var rows = g.downValues.map(function (d, i) {
      var tds = g.acrossValues.map(function (a, j) {
        var built = buildCell(pid, g, d, a, g.cells[i][j]);
        cells.push(built);
        return built.cell;
      });
      return h("tr", {}, h("th", { scope: "row", text: g.down + "=" + d }), tds);
    });
    return { rows: rows, cells: cells };
  }

  function buildTable(pid, g) {
    var head = h("tr", {}, h("th", { scope: "col", text: g.down + " down, " + g.across + " across" }),
      g.acrossValues.map(function (a) { return h("th", { scope: "col", text: g.across + "=" + a }); }));
    var body = buildBody(pid, g);
    var table = h("table", { class: "cmp-table sweep-table" },
      h("thead", {}, head), h("tbody", {}, body.rows));
    return { table: table, cells: body.cells };
  }

  function showResult(built, verdict, total) {
    var row = built.row;
    built.result.hidden = false;
    built.result.textContent = "";
    built.result.appendChild(h("strong", { text: Sweep.cellWord(row) }));
    Sweep.cellFacts(row, total).concat([Sweep.verdictText(verdict)]).forEach(function (line) {
      built.result.appendChild(document.createTextNode(" "));
      built.result.appendChild(h("span", { class: "sweep-line", text: line }));
    });
    built.cell.className = verdict.right ? "right" : "wrong";
  }

  function clearResults(play) {
    play.cells.forEach(function (built) {
      built.result.hidden = true;
      built.cell.className = "";
    });
    play.status.textContent = "";
    play.surprise.textContent = "";
  }

  function check(unit, play) {
    var marked = play.cells.filter(function (c) { return c.box.checked; }).map(function (c) { return c.key; });
    var result = Sweep.score(unit.sweep, marked);
    result.cells.forEach(function (verdict) {
      var built = play.cells.filter(function (c) { return c.key === verdict.key; })[0];
      showResult(built, verdict, unit.sweep.total);
    });
    play.status.textContent = Sweep.scoreLine(result);
    play.surprise.textContent = Sweep.surprises(unit.sweep);
  }

  function mount(root, unit) {
    var g = Sweep.grid(unit.sweep);
    if (!g) return;
    var play = buildTable(unit.id, g);
    play.status = h("p", { class: "sweep-score", role: "status" });
    play.surprise = h("p", { class: "sweep-surprise" });
    var button = h("button", { type: "button", class: "sweep-check", text: "Check" });
    var holder = S.$(".sweep-play", root);
    holder.appendChild(h("p", { class: "sweep-ask", text: "Mark the settings you expect never to return a stale value, then press Check." }));
    holder.appendChild(h("div", { class: "table-scroll", tabindex: "0", role: "region", "aria-label": "Settings to mark" }, play.table));
    holder.appendChild(h("p", { class: "actions" }, button));
    holder.appendChild(play.status);
    holder.appendChild(play.surprise);
    play.cells.forEach(function (c) { c.box.addEventListener("change", function () { clearResults(play); }); });
    button.addEventListener("click", function () { check(unit, play); });
    holder.hidden = false;
    S.$(".sweep-static", root).hidden = true;
  }

  S.sweepView = {
    init: function () {
      S.$$(".unit").forEach(function (unitEl) {
        var root = S.$(".sweep", unitEl);
        var unit = S.unitsById[unitEl.dataset.pattern];
        if (root && unit && unit.sweep) mount(root, unit);
      });
    },
  };
}());
