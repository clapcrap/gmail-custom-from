#!/usr/bin/env python3
"""Verify the .lang files and that UI strings are not hardcoded.

Checks:
  1. ja-JP.lang and en-US.lang have exactly the same keys (no duplicates).
  2. Placeholder sets ({0}, {1}, ...) match per key between languages.
  3. Every key referenced from code (t("..."), data-i18n attributes,
     loc.t/errf("..."), PowerShell T "...") exists in both files.
  4. No Japanese literals remain in UI code, except the Gmail DOM
     detection constants in extension/content.js (allowlisted below),
     which match Gmail's own UI labels rather than displaying text.
"""
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent
JP = re.compile(r"[぀-ヿ一-鿿]")

# Gmail DOM detection constants in content.js (see comments there).
JP_ALLOWLIST = [
    'const GMAIL_SEND_LABELS = ["送信", "Send"];',
    "'[download_url], [aria-label*=\"添付ファイルを削除\"], [aria-label*=\"Remove attachment\"]'",
    "dialog.querySelector('[aria-label*=\"下書きを破棄\"]') ||",
    "dialog.querySelector('[data-tooltip*=\"下書きを破棄\"]') ||",
    'if (t === "破棄" || t === "OK" || t === "Discard") {',
]


def parse_lang(path):
    entries = {}
    duplicates = []
    for line in path.read_text(encoding="utf-8").splitlines():
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        if "=" not in line:
            print(f"FAIL {path.name}: line without '=': {line!r}")
            sys.exit(1)
        key = line.split("=", 1)[0].strip()
        if key in entries:
            duplicates.append(key)
        entries[key] = line.split("=", 1)[1].strip()
    return entries, duplicates


def main():
    ja, ja_dup = parse_lang(ROOT / "lang/ja-JP.lang")
    en, en_dup = parse_lang(ROOT / "lang/en-US.lang")
    errors = []
    if ja_dup:
        errors.append(f"duplicate keys in ja-JP.lang: {ja_dup}")
    if en_dup:
        errors.append(f"duplicate keys in en-US.lang: {en_dup}")
    if set(ja) != set(en):
        errors.append(f"key mismatch: ja-only={sorted(set(ja)-set(en))} en-only={sorted(set(en)-set(ja))}")
    for key in set(ja) & set(en):
        ja_ph = set(re.findall(r"\{(\d+)\}", ja[key]))
        en_ph = set(re.findall(r"\{(\d+)\}", en[key]))
        if ja_ph != en_ph:
            errors.append(f"placeholder mismatch {key}: ja={sorted(ja_ph)} en={sorted(en_ph)}")

    # Referenced keys must exist.
    code_files = (
        list((ROOT / "extension").glob("*.js"))
        + list((ROOT / "extension").glob("*.html"))
        + [f for f in (ROOT / "helper").glob("*.go") if f.name != "helper_test.go"]
        + list((ROOT / "install").glob("*.ps1"))
    )
    ref_patterns = [
        re.compile(r"""\bt\("([a-z]+\.[A-Za-z]+)"\)"""),
        re.compile(r"""data-i18n(?:-placeholder|-title)?="([a-z]+\.[A-Za-z]+)\""""),
        re.compile(r"""loc\.(?:t|errf)\("([a-z]+\.[A-Za-z]+)\""""),
        re.compile(r"""\bT "([a-z]+\.[A-Za-z]+)\""""),
    ]
    referenced = set()
    for f in code_files:
        text = f.read_text(encoding="utf-8")
        for pat in ref_patterns:
            referenced.update(pat.findall(text))
    missing = sorted(k for k in referenced if k not in ja or k not in en)
    if missing:
        errors.append(f"referenced keys missing from lang files: {missing}")

    # No hardcoded Japanese in UI code (except detection constants).
    for f in code_files:
        for i, line in enumerate(f.read_text(encoding="utf-8").splitlines(), 1):
            if JP.search(line) and line.strip() not in JP_ALLOWLIST:
                errors.append(f"hardcoded Japanese: {f.relative_to(ROOT)}:{i}: {line.strip()}")

    if errors:
        for e in errors:
            print("FAIL", e)
        sys.exit(1)
    print(f"lang check OK: {len(ja)} keys, {len(referenced)} referenced, "
          f"ja/en parity + placeholders + no hardcoded Japanese "
          f"(except {len(JP_ALLOWLIST)} Gmail detection constants)")


if __name__ == "__main__":
    main()
