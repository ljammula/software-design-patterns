"""HTML for the comparisons: the "With and without" evidence in step 4, the sweep grid, and the Measured band.

Everything is built from a pattern's results.json (integers written by the Go comparison) and reads without scripts.
At Basics the short table shows and the full table folds; `src/level_view.js` does the folding and `src/sweep_view.js`
turns the static sweep table into the grid the reader marks."""
import html

from checks.comparisons import sweep_problems

SIM_NOTE = "These numbers come from the seeded simulator in this repo, not from measuring a real system."
GROUPS = {
    "safety": (("fault", "Fault cases"), ("no_fault", "No-fault cases")),
    "cost": (("all", "All cases"),),
}
SWEEP_NOTE = (
    "Each cell runs the with arm again with those settings over the same fault schedules. Stale reads counts the cases "
    "that returned a stale value; zero counts drawn cases only and proves nothing beyond them. Finished counts the cases "
    "where every operation completed, so a cell that is clean only by refusing to answer shows up there. Overlap is "
    "guaranteed when the two counts sum to more than the total."
)


def esc(value):
    return html.escape(str(value))


def percent(part, whole):
    """Whole percent for a bar; a part strictly between none and all never reads as empty or full."""
    if whole <= 0:
        return 0
    share = part * 100 // whole
    return min(max(share, 1), 99) if 0 < part < whole else share


def bar(part, whole):
    """A bar drawn by CSS from two integers; the numbers beside it carry the same fact."""
    return f'<span class="bar" style="--pct:{percent(part, whole)}"><span class="bar-fill"></span></span>'


def summary(report, arm, group):
    node = report.get("arms", {})
    for key in (arm, group):
        node = node.get(key, {}) if isinstance(node, dict) else {}
    return node if isinstance(node, dict) else {}


def metric_label(metric):
    name = str(metric.get("name", "")).replace("_", " ")
    unit = str(metric.get("unit", ""))
    return name if unit in ("", name) else f"{name} ({unit})"


def correct_cell(s):
    cases = s.get("cases", 0)
    return f'{s.get("correct", 0)} of {cases}{bar(s.get("correct", 0), cases)}'


def completed_cell(s):
    attempted = s.get("attempted", 0)
    return f'{s.get("acked", 0)} of {attempted}{bar(s.get("acked", 0), attempted)}'


def spread_text(m, cases):
    if not m.get("n"):
        return "no values"
    text = f'{m["min"]} / {m["median"]} / {m["max"]}'
    return text + f' (n={m["n"]})' if m["n"] < cases else text


def metric_rows(report, without, with_):
    rows = []
    for i, metric in enumerate(report.get("metrics", [])):
        cells = []
        for s in (without, with_):
            ms = s.get("metrics", [])
            cells.append(spread_text(ms[i], s.get("cases", 0)) if i < len(ms) else "no values")
        rows.append((f"{metric_label(metric)}, min / median / max", *cells))
    return rows


def group_rows(report, group):
    without, with_ = summary(report, "without", group), summary(report, "with", group)
    rows = [("Cases", str(without.get("cases", 0)), str(with_.get("cases", 0)))]
    if report["kind"] == "safety":
        rows.append(("Correct", correct_cell(without), correct_cell(with_)))
    rows.append(("Operations completed", completed_cell(without), completed_cell(with_)))
    return rows + metric_rows(report, without, with_)


def arm_header():
    return ('<th scope="col">Measure</th><th scope="col" class="arm-h without">Without</th>'
            '<th scope="col" class="arm-h with">With</th>')


def table(caption, head, body, label, css="cmp-table"):
    """A scrollable, focusable table under its caption, then the fixed simulator sentence."""
    return (
        f'<div class="cmp-fig"><div class="table-scroll" tabindex="0" role="region" aria-label="{esc(label)}">'
        f'<table class="{css}"><caption>{esc(caption)}</caption><thead><tr>{head}</tr></thead>'
        f'<tbody>{body}</tbody></table></div><p class="muted cmp-sim">{esc(SIM_NOTE)}</p></div>'
    )


def row_html(cells):
    label, without, with_ = cells
    return f'<tr><th scope="row">{esc(label)}</th><td class="without">{without}</td><td class="with">{with_}</td></tr>'


def arms_caption(report, group_name, cases):
    return f'Without: {report["without"]}. With: {report["with"]}. {group_name}: {cases} drawn.'


def group_table(report, group, name):
    cases = summary(report, "without", group).get("cases", 0)
    if not cases:
        return ""
    body = "".join(row_html(r) for r in group_rows(report, group))
    return table(arms_caption(report, name, cases), arm_header(), body, f"{name}, with and without")


def meaning_line(report):
    """One plain line saying what the short table means."""
    if report["kind"] == "cost":
        claim = report.get("claim") or {}
        return ("The stated bound held: " if claim.get("ok") else "The stated bound did not hold: ") + str(claim.get("statement", ""))
    without, with_ = summary(report, "without", "fault"), summary(report, "with", "fault")
    return (f'In the {with_.get("cases", 0)} fault cases the rule held {without.get("correct", 0)} times without the pattern '
            f'and {with_.get("correct", 0)} times with it.')


def short_table(report):
    """The Basics view. A safety comparison shows the correct counts; a cost comparison has no correct count and shows
    its claim line. Empty when the group has no cases."""
    if report["kind"] == "cost":
        return f'<div class="cmp-short">{claim_block(report)}</div>'
    without, with_ = summary(report, "without", "fault"), summary(report, "with", "fault")
    if not without.get("cases"):
        return ""
    body = row_html(("Correct", correct_cell(without), correct_cell(with_)))
    caption = arms_caption(report, "Fault cases", without.get("cases", 0))
    return f'<div class="cmp-short">{table(caption, arm_header(), body, "Correct, with and without")}<p>{esc(meaning_line(report))}</p></div>'


def result_word(metric, without, with_):
    """"better", "worse" or "same" for one measure, from which direction the metric says is better."""
    if without == with_:
        return "same"
    lower = metric.get("better") != "higher"
    return "better" if (with_ < without) == lower else "worse"


def result_cell(metric, without, with_, claimed):
    word = result_word(metric, without, with_)
    if not claimed:
        return f"<td>{word}</td>"
    word = f'<strong class="loses">{word}</strong>' if word == "worse" else word
    return f"<td>{word} (claimed)</td>"


def param_value_rows(metrics, param, row):
    value = esc(row.get("value"))
    if row.get("absent"):
        return f'<tr><th scope="row">{value}</th><td colspan="4">not measured: no case finished at this value</td></tr>'
    rows = []
    for i, metric in enumerate(metrics):
        without, with_ = row["without"][i], row["with"][i]
        claimed = bool(param.get("claim_metric")) and metric.get("name") == param["claim_metric"]
        lead = f'<th scope="row" rowspan="{len(metrics)}">{value}</th>' if i == 0 else ""
        rows.append(f'<tr>{lead}<td>{esc(metric_label(metric))}</td><td class="without">{esc(without)}</td>'
                    f'<td class="with">{esc(with_)}</td>{result_cell(metric, without, with_, claimed)}</tr>')
    return "".join(rows)


def param_rows(report, param):
    metrics = report.get("metrics", [])
    return "".join(param_value_rows(metrics, param, row) for row in param.get("rows", []))


def param_tables(report):
    """One table per swept parameter: a row per value and measure, both arms side by side and whether the pattern
    made that measure better, worse or left it the same. A worse claimed measure is the one marked as a loss."""
    out = []
    for param in report.get("params", []):
        head = (f'<th scope="col">{esc(param.get("name"))}</th><th scope="col">Measure</th>'
                '<th scope="col" class="arm-h without">Without</th><th scope="col" class="arm-h with">With</th>'
                '<th scope="col">Result</th>')
        caption = f'{param.get("name")}: median of each measure, without and with the pattern, at every value.'
        out.append(table(caption, head, param_rows(report, param), f'{param.get("name")}, both arms', "cmp-table param-table"))
    return "".join(out)


def claim_block(report):
    claim = report.get("claim") or {}
    held = claim.get("ok") is True
    word = "Held" if held else "Did not hold"
    return f'<p class="claim {"held" if held else "lost"}"><strong>{word}.</strong> {esc(claim.get("statement", ""))}</p>'


def distribution_block(report):
    return (f'<details class="cmp-deep cmp-method" open><summary>How the faults were drawn</summary>'
            f'<p>{esc(report.get("distribution", ""))}</p></details>')


def why_block(why):
    if not why:
        return ""
    return f'<details class="why-prompt compare-why"><summary>{esc(why["prompt"])}</summary><p>{esc(why["answer"])}</p></details>'


def sweep_cell_word(row):
    return "never stale" if row["cases"] - row["correct"] == 0 else "sometimes stale"


def sweep_facts(row, total):
    """The lines a cell shows; the same facts, in the same words, as `cellFacts` in src/sweep.js."""
    lines = [f'stale reads: {row["cases"] - row["correct"]}', f'finished: {row["completed"]} of {row["cases"]}']
    if total:
        lines.append("overlap: guaranteed" if sum(row["values"][:2]) > total else "overlap: no guarantee")
    if row["completed"] * 2 < row["cases"]:
        lines.append("often unavailable")
    return lines


def sweep_cell(row, total):
    key = ",".join(str(v) for v in row["values"])
    facts = "<br> ".join(esc(line) for line in sweep_facts(row, total))
    return f'<td data-key="{esc(key)}"><strong>{sweep_cell_word(row)}</strong><br> {facts}</td>'


def sweep_grid_table(sweep):
    total = sweep.get("total", 0)
    down, across = sweep["params"]
    rows = {tuple(r["values"]): r for r in sweep["rows"]}
    corner = f'<th scope="col">{esc(down["name"])} down, {esc(across["name"])} across</th>'
    head = corner + "".join(f'<th scope="col">{esc(across["name"])}={v}</th>' for v in across["values"])
    body = "".join(
        f'<tr><th scope="row">{esc(down["name"])}={d}</th>' + "".join(sweep_cell(rows[(d, a)], total) for a in across["values"]) + "</tr>"
        for d in down["values"]
    )
    return (f'<thead><tr>{head}</tr></thead><tbody>{body}</tbody>')


def sweep_list_table(sweep):
    names = [p["name"] for p in sweep["params"]]
    head = "".join(f'<th scope="col">{esc(n)}</th>' for n in names) + '<th scope="col">Stale reads</th><th scope="col">Finished</th>'
    body = "".join(
        "<tr>" + "".join(f"<td>{v}</td>" for v in r["values"])
        + f'<td>{r["cases"] - r["correct"]}</td><td>{r["completed"]} of {r["cases"]}</td></tr>'
        for r in sweep["rows"]
    )
    return f'<thead><tr>{head}</tr></thead><tbody>{body}</tbody>'


def sweep_block(report):
    sweep = report.get("sweep")
    if not sweep:
        return ""
    names = " and ".join(p["name"] for p in sweep["params"])
    inner = sweep_grid_table(sweep) if len(sweep["params"]) == 2 else sweep_list_table(sweep)
    caption = f"Recorded result for every {names} setting over the fault cases"
    return (
        '<div class="sweep"><h5>Try the numbers</h5>'
        f'<div class="sweep-static"><div class="table-scroll" tabindex="0" role="region" aria-label="{esc(caption)}">'
        f'<table class="cmp-table sweep-table"><caption>{esc(caption)}.</caption>{inner}</table></div></div>'
        '<div class="sweep-play" hidden></div>'
        f'<p class="muted cmp-sim">{esc(SIM_NOTE)}</p>'
        f'<details class="cmp-deep sweep-explain" open><summary>What the grid shows</summary><p>{esc(SWEEP_NOTE)}</p></details></div>'
    )


def usable(report):
    """True for a results object with the header the renderer reads; the comparisons check reports any other."""
    return (isinstance(report, dict) and report.get("kind") in GROUPS
            and all(isinstance(report.get(k), str) for k in ("without", "with", "distribution"))
            and not ("sweep" in report and sweep_problems(report["sweep"])))


def render_compare(report, why=None):
    """The step 4 evidence block for one pattern, or "" when it has no usable comparison."""
    if not usable(report):
        return ""
    groups = "".join(group_table(report, g, name) for g, name in GROUPS[report["kind"]])
    claim = claim_block(report) if report["kind"] == "cost" else ""
    detail = claim + groups + (param_tables(report) if report["kind"] == "cost" else "")
    return (
        '<div class="block compare"><h4>With and without</h4>' + short_table(report)
        + f'<details class="cmp-full" open><summary>Full table</summary>{detail}</details>'
        + distribution_block(report) + why_block(why) + sweep_block(report) + "</div>"
    )


def headline_index(report, group, wanted):
    """Index of the Measured band's metric: the one the pattern names, else the first whose medians differ between
    the arms, else the first."""
    metrics = report.get("metrics", [])
    names = [m.get("name") for m in metrics]
    if wanted in names:
        return names.index(wanted)
    medians = [[m.get("median") if m.get("n") else None for m in summary(report, arm, group).get("metrics", [])] for arm in ("without", "with")]
    for i in range(len(names)):
        if i < len(medians[0]) and i < len(medians[1]) and medians[0][i] != medians[1][i]:
            return i
    return 0


def headline_cells(report, index):
    """(without, with) medians of the Measured band's metric, over fault cases for a safety comparison."""
    group = "fault" if report["kind"] == "safety" else "all"
    cells = []
    for arm in ("without", "with"):
        ms = summary(report, arm, group).get("metrics", [])
        value = ms[index].get("median") if index < len(ms) and ms[index].get("n") else None
        cells.append("no values" if value is None else str(value))
    return cells[0], cells[1]


def measured_row(pid, title, report, wanted=None):
    group = "fault" if report["kind"] == "safety" else "all"
    if report["kind"] == "safety":
        correct = (f'{summary(report, "without", group).get("correct", 0)} of {summary(report, "without", group).get("cases", 0)}',
                   f'{summary(report, "with", group).get("correct", 0)} of {summary(report, "with", group).get("cases", 0)}')
    else:
        held = (report.get("claim") or {}).get("ok") is True
        correct = ("not measured", "claim held" if held else "claim did not hold")
    index = headline_index(report, group, wanted)
    cost = headline_cells(report, index)
    name = metric_label(report["metrics"][index]) if report.get("metrics") else ""
    return (f'<tr><th scope="row"><a href="#u-{esc(pid)}">{esc(title)}</a></th><td>{esc(report["kind"])}</td>'
            f'<td class="without">{esc(correct[0])}</td><td class="with">{esc(correct[1])}</td>'
            f'<td>{esc(name)}</td><td class="without">{esc(cost[0])}</td><td class="with">{esc(cost[1])}</td></tr>')


def render_measured(patterns, results):
    """The Measured band: one row per pattern that has a comparison, in the patterns' order."""
    rows = [measured_row(p["id"], p["title"], results[p["id"]], p.get("headline_metric")) for p in patterns if usable(results.get(p["id"]))]
    if not rows:
        return ""
    head = ('<th scope="col">Pattern</th><th scope="col">Kind</th><th scope="col" class="arm-h without">Correct without</th>'
            '<th scope="col" class="arm-h with">Correct with</th><th scope="col">Headline measure</th>'
            '<th scope="col" class="arm-h without">Median without</th><th scope="col" class="arm-h with">Median with</th>')
    caption = "Each compared pattern against its absence: correct in the fault cases, and the median of its headline measure."
    return (
        '<section class="band" id="measured" aria-labelledby="measured-h"><h2 id="measured-h">Measured</h2>'
        + table(caption, head, "".join(rows), "Measured comparisons") + "</section>"
    )
