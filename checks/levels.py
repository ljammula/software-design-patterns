"""Reader levels: the plain-language fields, the glossary and the jargon list.

`plain` and `everyday` are for newcomers, so they are held to short sentences, no long words and no unexplained jargon:
a jargon-list term must be a glossary term, and a glossary term used in them must be listed in the pattern's `terms`."""
import json
import re
from collections import namedtuple

LEVELS = (1, 2, 3)
PLAIN_WORDS = 50
EVERYDAY_WORDS = 40
DEEP_POINTS = range(2, 6)
WHY_WORDS = 60
DEFINITION_WORDS = 30
GLOSS_WORDS = 30
MAX_SENTENCE_AVERAGE = 20
MAX_SYLLABLES = 4
# A term also matches with these endings, so the glossary key "replica" covers "replicas".
ENDINGS = r"(?:s|es|d|ed|ing|ment|ments)?"
WORD = re.compile(r"[A-Za-z][A-Za-z'-]*")
SENTENCE_END = re.compile(r"[.!?]+(?:\s+|$)")
DOUBLING = re.compile(r"[^aeiou][aeiouy][^aeiouwxy]$")  # commit -> committed, committing
VOWELS = re.compile(r"[aeiouy]+")

Vocab = namedtuple("Vocab", "glossary jargon")
EMPTY_VOCAB = Vocab({}, [])


def filled(value):
    return isinstance(value, str) and bool(value.strip())


def valid_level(value):
    """A level is a plain int from 1 to 3 (not a bool, not 2.0)."""
    return isinstance(value, int) and not isinstance(value, bool) and value in LEVELS


def term_source(term):
    """Regex source for a glossary term: its words, the last one inflected (replicas, acknowledging, latencies)."""
    *head, last = term.split()
    forms = [re.escape(last) + ENDINGS]
    if last.endswith("e"):
        forms.append(re.escape(last[:-1]) + "ing")
    if last.endswith("y"):
        forms.append(re.escape(last[:-1]) + "(?:ies|ied)")
    if DOUBLING.search(last):
        forms.append(re.escape(last + last[-1]) + "(?:ed|ing|er)")
    words = [re.escape(w) for w in head] + ["(?:" + "|".join(forms) + ")"]
    return r"\s+".join(words)


def term_regex(term):
    return re.compile(r"\b" + term_source(term) + r"\b", re.I)


def uses(text, term):
    return bool(term_regex(term).search(text))


def syllables(word):
    """A stdlib estimate: vowel groups, less a silent final e. Good enough to flag long words, not to count exactly."""
    w = word.lower().strip("'-")
    count = len(VOWELS.findall(w))
    if count > 1 and w.endswith("e") and not w.endswith(("le", "ee", "ie")):
        count -= 1
    return max(count, 1)


def sentence_count(text):
    return len([s for s in SENTENCE_END.split(text.strip()) if s.strip()])


def average_sentence_words(text):
    count = sentence_count(text)
    return len(WORD.findall(text)) / count if count else 0.0


def without_terms(text, terms):
    """The text with every glossary term (longest first) cut out."""
    for term in sorted(terms, key=len, reverse=True):
        text = term_regex(term).sub(" ", text)
    return text


def long_words(text, glossary):
    """Words with a part (split at hyphens) over the syllable limit: 'read-your-writes' is three short words."""
    words = WORD.findall(without_terms(text, glossary))
    return [w for w in words if any(syllables(part) > MAX_SYLLABLES for part in w.split("-") if part)]


def over_words(label, name, value, cap):
    words = len(value.split()) if isinstance(value, str) else 0
    return [f"{label}: {name} has {words} words, cap is {cap}"] if words > cap else []


def plain_text_problems(label, name, text, vocab):
    """Readability and vocabulary of one plain-language field (already known to be filled)."""
    problems = []
    average = average_sentence_words(text)
    if average > MAX_SENTENCE_AVERAGE:
        problems.append(f"{label}: {name} averages {average:.1f} words a sentence, cap is {MAX_SENTENCE_AVERAGE}")
    problems += [f"{label}: {name} uses {w!r}, over {MAX_SYLLABLES} syllables and not a glossary term"
                 for w in long_words(text, vocab.glossary)]
    problems += [f"{label}: {name} uses the jargon term {t!r}, which is not in glossary.json"
                 for t in vocab.jargon if t not in vocab.glossary and uses(text, t)]
    return problems


def unlisted_terms(label, name, text, terms, vocab):
    return [f"{label}: {name} uses the glossary term {t!r}, which is not in terms"
            for t in vocab.glossary if t not in terms and uses(text, t)]


def prose_problems(label, p, vocab):
    problems = []
    terms = p.get("terms") if isinstance(p.get("terms"), list) else []
    for name, cap in (("plain", PLAIN_WORDS), ("everyday", EVERYDAY_WORDS)):
        text = p.get(name)
        if not filled(text):
            problems.append(f"{label}: {name} is missing or empty")
            continue
        problems += over_words(label, name, text, cap)
        problems += plain_text_problems(label, name, text, vocab)
        problems += unlisted_terms(label, name, text, terms, vocab)
    return problems


def deep_dive_problems(label, points):
    if not isinstance(points, list) or len(points) not in DEEP_POINTS:
        return [f"{label}: deep_dive needs {DEEP_POINTS.start} to {DEEP_POINTS.stop - 1} points"]
    problems = []
    for i, point in enumerate(points):
        if not (isinstance(point, dict) and filled(point.get("point")) and filled(point.get("why"))):
            problems.append(f"{label}: deep_dive point {i} needs a point and a why")
        else:
            problems += over_words(label, f"deep_dive point {i} why", point["why"], WHY_WORDS)
    return problems


def terms_problems(label, terms, vocab):
    if not isinstance(terms, list) or not all(filled(t) for t in terms):
        return [f"{label}: terms must be a list of glossary keys"]
    return [f"{label}: term {t!r} is not in glossary.json" for t in terms if t not in vocab.glossary]


def gloss_problems(label, example):
    """Each gloss belongs to a line of the recorded output and is short."""
    glosses = example.get("glosses") if isinstance(example, dict) else None
    if glosses is None:
        return []
    if not isinstance(glosses, dict):
        return [f"{label}: example glosses must be an object"]
    lines = {line.strip() for line in str(example.get("expect", "")).splitlines()}
    problems = []
    for line, text in glosses.items():
        if line not in lines:
            problems.append(f"{label}: gloss for {line!r} matches no line of example.expect")
        elif not filled(text):
            problems.append(f"{label}: gloss for {line!r} is empty")
        else:
            problems += over_words(label, f"gloss for {line!r}", text, GLOSS_WORDS)
    return problems


def check_level_problems(label, questions):
    return [f"{label}: check {i} level must be 1, 2 or 3" for i, q in enumerate(questions)
            if isinstance(q, dict) and not valid_level(q.get("level"))]


def level_problems(label, p, vocab=EMPTY_VOCAB):
    problems = [] if valid_level(p.get("level")) else [f"{label}: level must be 1, 2 or 3"]
    problems += prose_problems(label, p, vocab)
    problems += deep_dive_problems(label, p.get("deep_dive"))
    problems += terms_problems(label, p.get("terms"), vocab)
    problems += gloss_problems(label, p.get("example"))
    if isinstance(p.get("checks"), list):
        problems += check_level_problems(label, p["checks"])
    return problems


def glossary_entry_problems(glossary):
    problems = []
    for term, entry in glossary.items():
        if not re.fullmatch(r"[a-z]+(?: [a-z]+)*", term):
            problems.append(f"glossary: key {term!r} must be lower-case words")
        if not (isinstance(entry, dict) and filled(entry.get("definition"))):
            problems.append(f"glossary: {term} needs a definition")
            continue
        problems += over_words("glossary", f"{term} definition", entry["definition"], DEFINITION_WORDS)
        see = entry.get("see")
        if not (isinstance(see, list) and all(filled(s) for s in see)):
            problems.append(f"glossary: {term} see must be a list of pattern ids")
    return problems


PROSE_FIELDS = ("summary", "problem", "use_when", "not_for", "cost", "breaks_when", "plain", "everyday")


def pattern_text(p):
    """The prose of a pattern, where a glossary term it lists should occur."""
    parts = [p[f] for f in PROSE_FIELDS if isinstance(p.get(f), str)]
    for point in p.get("deep_dive") if isinstance(p.get("deep_dive"), list) else []:
        parts += [point[k] for k in ("point", "why") if isinstance(point, dict) and isinstance(point.get(k), str)]
    return "\n".join(parts)


def glossary_problems(glossary, patterns):
    """Every entry is well formed; each `see` id is a pattern; each term is listed by a pattern whose text uses it."""
    problems = glossary_entry_problems(glossary)
    ids = {p.get("id") for p in patterns}
    for term, entry in glossary.items():
        see = entry.get("see") if isinstance(entry, dict) and isinstance(entry.get("see"), list) else []
        problems += [f"glossary: {term} sees {s!r}, which is not a pattern id" for s in see if s not in ids]
        listing = [p for p in patterns if isinstance(p.get("terms"), list) and term in p["terms"]]
        if not listing:
            problems.append(f"glossary: {term} is not used by any pattern")
        elif not any(uses(pattern_text(p), term) for p in listing):
            problems.append(f"glossary: {term} is listed but never occurs in the text of a pattern that lists it")
    return problems


def read_json(tree, path):
    if path not in tree.paths():
        return None
    return json.loads(tree.read_bytes(path).decode("utf-8"))


def load_vocab(tree):
    """(Vocab, problems) from glossary.json and jargon.txt; a missing file is empty, a malformed one is a problem."""
    try:
        glossary = read_json(tree, "glossary.json") or {}
    except (ValueError, UnicodeDecodeError) as e:
        return EMPTY_VOCAB, [f"glossary.json: cannot parse: {e}"]
    if not isinstance(glossary, dict):
        return EMPTY_VOCAB, ["glossary.json: not an object"]
    text = tree.read_bytes("jargon.txt").decode("utf-8") if "jargon.txt" in tree.paths() else ""
    jargon = [line.strip().lower() for line in text.splitlines() if line.strip() and not line.startswith("#")]
    return Vocab(glossary, jargon), []


def path_order_problems(path_id, order, levels, requires):
    """Problems with one path's pattern order: a level 1 pattern after a higher one, or a pattern ahead of one it
    requires. `order` is the ids; `levels` and `requires` map an id to its level / required ids (a missing id is
    unknown and skipped, so planned patterns are held to the level rule only)."""
    problems = []
    position = {pid: i for i, pid in enumerate(order)}
    first_higher = next((pid for pid in order if levels.get(pid, 1) != 1), None)
    for pid in order:
        if levels.get(pid) == 1 and first_higher is not None and position[pid] > position[first_higher]:
            problems.append(f"paths: {path_id}: level 1 pattern {pid} comes after {first_higher}")
    for pid in order:
        for need in requires.get(pid, []):
            if need in position and position[need] > position[pid]:
                problems.append(f"paths: {path_id}: {pid} comes before {need}, which it requires")
    return problems
