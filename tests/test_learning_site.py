"""The learning site's fixed rules: banned features stay out of docs/, and the colour tokens keep their contrast."""
import re
import unittest

from helpers import ROOT

BANNED = ("Notification", "setAppBadge", "fetch(", "XMLHttpRequest", "sendBeacon", "streak")
TEXT_RATIO = 4.5
LARGE_AND_FOCUS_RATIO = 3.0
# (text token, background token, minimum ratio): body and control text 4.5, focus rings and large type 3.
PAIRS = (
    ("ink", "bg", TEXT_RATIO), ("ink", "surface", TEXT_RATIO), ("muted", "bg", TEXT_RATIO), ("muted", "surface", TEXT_RATIO),
    ("accent", "bg", TEXT_RATIO), ("accent", "surface", TEXT_RATIO), ("on-accent", "accent", TEXT_RATIO),
    ("without", "without-bg", TEXT_RATIO), ("without", "surface", TEXT_RATIO), ("without", "bg", TEXT_RATIO),
    ("with", "with-bg", TEXT_RATIO), ("with", "surface", TEXT_RATIO),
    ("ink", "without-bg", TEXT_RATIO), ("ink", "with-bg", TEXT_RATIO), ("muted", "with-bg", TEXT_RATIO),
    ("accent", "bg", LARGE_AND_FOCUS_RATIO),
)


def token_blocks(css):
    """({token: hex} for the light scheme, {token: hex} for the dark scheme, which overrides the light one)."""
    light = re.search(r"^:root \{(.*?)^\}", css, re.S | re.M).group(1)
    dark = re.search(r"prefers-color-scheme: dark\) \{\s*:root \{(.*?)\}\s*\}", css, re.S).group(1)
    read = lambda block: dict(re.findall(r"--([\w-]+):\s*(#[0-9a-fA-F]{6})", block))
    return read(light), {**read(light), **read(dark)}


def luminance(hex_color):
    channels = [int(hex_color[i:i + 2], 16) / 255 for i in (1, 3, 5)]
    lin = [c / 12.92 if c <= 0.03928 else ((c + 0.055) / 1.055) ** 2.4 for c in channels]
    return 0.2126 * lin[0] + 0.7152 * lin[1] + 0.0722 * lin[2]


def ratio(a, b):
    hi, lo = sorted((luminance(a), luminance(b)), reverse=True)
    return (hi + 0.05) / (lo + 0.05)


class ContrastTest(unittest.TestCase):
    def test_ratio_of_black_on_white(self):
        self.assertAlmostEqual(ratio("#000000", "#ffffff"), 21.0)

    def test_every_pair_meets_its_ratio_in_both_schemes(self):
        css = (ROOT / "src" / "style.css").read_text(encoding="utf-8")
        for scheme, tokens in zip(("light", "dark"), token_blocks(css)):
            for text, background, minimum in PAIRS:
                with self.subTest(scheme=scheme, text=text, background=background):
                    got = ratio(tokens[text], tokens[background])
                    self.assertGreaterEqual(got, minimum, f"{text} on {background} is {got:.2f}")


class BannedTest(unittest.TestCase):
    def test_docs_hold_no_banned_token(self):
        found = []
        for path in sorted((ROOT / "docs").rglob("*")):
            if path.is_file():
                text = path.read_text(encoding="utf-8")
                found += [f"{path.name}: {t}" for t in BANNED if t.lower() in text.lower()]
        self.assertEqual(found, [])

    def test_the_check_would_catch_a_token(self):
        self.assertTrue(any(t.lower() in "navigator.sendBeacon(u)".lower() for t in BANNED))


if __name__ == "__main__":
    unittest.main()
