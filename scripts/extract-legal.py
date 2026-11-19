#!/usr/bin/env python3
"""Regenerate the legal page templates from the old WordPress database dump.

The legal text must stay verbatim, so it is generated from the dump rather
than retyped. Only the formatting is changed:

  * Divi shortcodes are stripped.
  * Section headings, which the original encoded inconsistently as either
    "<p>N.<strong> Title</strong></p>" or
    "<ol start=N><li><strong> Title</strong></li></ol>",
    all become "<h2>N. Title</h2>". That gives one heading style, a correct
    heading order and real landmarks for screen readers.
  * Empty "<p>&nbsp;</p>" paragraphs are dropped.
  * The leading post date is moved into a <time> element.

The only changes to the words themselves are the owner-approved factual
corrections in CORRECTIONS below, which are printed when applied.

Nothing from the dump is executed; it is parsed as text.

Usage:  OLD_SITE_DUMP=./fun4brain.ch/<dump>.gz python3 scripts/extract-legal.py
"""
from __future__ import annotations

import html
import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import sqlparse  # noqa: E402

PREFIX = "wp_1154822_"

# post ID -> (template file, <h1>, intro comment)
PAGES = {
    "108": ("agb.html", "Allgemeine Geschäftsbedingungen", 108),
    "3": ("datenschutzerklaerung.html", "Datenschutzerklärung", 3),
}

# Owner-approved corrections to the legal text.
#
# The legal pages are otherwise reproduced word for word. Each entry here is a
# factual error the site owner explicitly asked to have fixed, applied at
# generation time rather than by hand-editing the generated template, so
# regenerating cannot quietly reintroduce it.
#
# Every correction must still match the dump: if the source text changes, the
# script fails loudly instead of silently skipping the fix.
#
# post ID -> [(wrong, right, why)]
CORRECTIONS = {
    # The Datenschutzerklärung gave the company address as
    # "Bänkliholzstrasse 13". The Impressum (post 120) and AGB §1.1
    # (post 108) both say "Bänkliholzweg 13", which the owner confirmed on
    # 2026-11-20 is the correct address.
    "3": [
        (
            "Bänkliholzstrasse 13",
            "Bänkliholzweg 13",
            "wrong street type; Impressum and AGB both say -weg",
        )
    ],
}



SHORTCODE = re.compile(r"\[/?et_pb_[a-z_0-9]+(?:\s+[a-z_0-9]+=\"[^\"]*\")*\s*/?\]", re.I)
HEAD_P = re.compile(r"<p>\s*(\d+)\.\s*<strong>\s*(.*?)\s*</strong>\s*</p>", re.I | re.S)
HEAD_OL = re.compile(
    r"<ol[^>]*start=\"(\d+)\"[^>]*>\s*<li>\s*<strong>\s*(.*?)\s*</strong>\s*</li>\s*</ol>",
    re.I | re.S,
)
HEAD_OL1 = re.compile(
    r"<ol>\s*<li>\s*<strong>\s*(.*?)\s*</strong>\s*</li>\s*</ol>", re.I | re.S
)
DATE_P = re.compile(r"<p>\s*([A-Z][a-z]{2} \d{1,2}, \d{4})\s*</p>", re.I)

MONTHS = {
    "Jan": "Januar", "Feb": "Februar", "Mar": "März", "Apr": "April",
    "May": "Mai", "Jun": "Juni", "Jul": "Juli", "Aug": "August",
    "Sep": "September", "Oct": "Oktober", "Nov": "November", "Dec": "Dezember",
}


def iso_date(text: str) -> str:
    m = re.match(r"([A-Z][a-z]{2}) (\d{1,2}), (\d{4})", text)
    if not m:
        return ""
    months = list(MONTHS)
    return f"{m.group(3)}-{months.index(m.group(1)) + 1:02d}-{int(m.group(2)):02d}"


def prose_html(content: str) -> tuple[str, str]:
    """Return (date_text, prose_html) for one page's post_content."""
    body = SHORTCODE.sub("", content)
    body = re.sub(r"<!--.*?-->", "", body, flags=re.S)

    date_text = ""
    m = DATE_P.search(body)
    if m:
        date_text = m.group(1)
        body = body.replace(m.group(0), "", 1)

    # Section headings: three spellings in the original, one in the output.
    counter = [0]

    def ol_sub(mo: re.Match) -> str:
        return f"<h2>{mo.group(1)}. {mo.group(2).strip()}</h2>"

    def ol1_sub(mo: re.Match) -> str:
        counter[0] = 1
        return f"<h2>1. {mo.group(1).strip()}</h2>"

    body = HEAD_OL.sub(ol_sub, body)
    body = HEAD_OL1.sub(ol1_sub, body)
    body = HEAD_P.sub(lambda mo: f"<h2>{mo.group(1)}. {mo.group(2).strip()}</h2>", body)

    # Outbound links get rel="noopener noreferrer" and a small external-link
    # icon, so it is visible that the link leaves the site. The link text and
    # the href itself are left exactly as the original had them.
    def ext_link(mo):
        href, text = mo.group(1), mo.group(2)
        if href.startswith(("http://", "https://")) and "fun4brain.ch" not in href:
            return (
                '<a href="' + href + '" rel="noopener noreferrer">' + text
                + '{{ icon "external-link" "ml-1 inline size-4 align-baseline" }}</a>'
            )
        return mo.group(0)

    body = re.sub(r'<a href="([^"]+)"[^>]*>(.*?)</a>', ext_link, body, flags=re.S)

    # Drop empty paragraphs.
    body = re.sub(r"<p>(?:\s|&nbsp;| )*</p>", "", body)
    body = re.sub(r"\n{3,}", "\n\n", body).strip()
    return date_text, body


def indent(block: str, spaces: int) -> str:
    pad = " " * spaces
    return "\n".join(pad + ln if ln.strip() else "" for ln in block.splitlines())


def main() -> int:
    dump = os.environ.get("OLD_SITE_DUMP")
    if not dump or not os.path.exists(dump):
        print(
            "OLD_SITE_DUMP is not set or does not exist.\n"
            "Set it in mise.local.toml (see mise.local.toml.example).",
            file=sys.stderr,
        )
        return 1

    cols = sqlparse.columns(dump, PREFIX + "posts")
    rows = {
        dict(zip(cols, r))["ID"]: dict(zip(cols, r))
        for r in sqlparse.table_rows(dump, PREFIX + "posts")
    }

    out_dir = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "web", "templates", "pages")
    for pid, (fname, h1, _) in PAGES.items():
        post = rows.get(pid)
        if post is None:
            print(f"post {pid} not found in dump", file=sys.stderr)
            return 1
        content = post["post_content"]
        for wrong, right, why in CORRECTIONS.get(pid, []):
            if wrong not in content:
                print(
                    f"post {pid}: correction {wrong!r} -> {right!r} no longer "
                    f"matches the dump; review it ({why})",
                    file=sys.stderr,
                )
                return 1
            content = content.replace(wrong, right)
            print(f"  corrected in post {pid}: {wrong!r} -> {right!r}  ({why})")

        date_text, body = prose_html(content)
        iso = iso_date(date_text)
        de_date = date_text
        m = re.match(r"([A-Z][a-z]{2}) (\d{1,2}), (\d{4})", date_text)
        if m:
            de_date = f"{int(m.group(2))}. {MONTHS[m.group(1)]} {m.group(3)}"

        page = ['{{ define "main" }}']
        page.append(
            f"<!-- Text verbatim from wp_posts ID {pid} "
            f'("{post["post_title"]}", post_modified {post["post_modified"]}).\n'
            "     Generated by scripts/extract-legal.py; only the formatting is new:\n"
            "     Divi shortcodes removed and the numbered section headings\n"
            "     normalised to <h2>. Do not hand-edit the prose here. -->"
        )
        page.append('<section class="mx-auto max-w-3xl px-4 py-12 sm:px-6">')
        page.append(f'  <h1 class="text-3xl leading-tight sm:text-4xl">{html.escape(h1)}</h1>')
        if iso:
            page.append(
                f'  <p class="mt-3 text-sm text-ink-muted">\n'
                f'    Stand: <time datetime="{iso}">{de_date}</time>\n'
                f"  </p>"
            )
        page.append('  <div class="prose-legal mt-8">')
        page.append(indent(body, 4))
        page.append("  </div>")
        page.append("</section>")
        page.append("{{ end }}")

        path = os.path.join(out_dir, fname)
        with open(path, "w", encoding="utf-8") as fh:
            fh.write("\n".join(page) + "\n")
        print(f"wrote {os.path.relpath(path)}  ({len(body)} bytes of prose)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
