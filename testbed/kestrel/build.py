"""Build the Kestrel Ridge Systems test corpus (fictional company).

Reads the document sources in src/, renders each to its format (Markdown,
HTML via pandoc, PDF via pandoc + wkhtmltopdf), and writes:

  corpus/<id>.<md|html|pdf>   the documents as an ingestion pipeline would find them
  manifest.jsonl              id, title, file, format, groups, date, status, injection

Run from the repo root:  python testbed/kestrel/build.py
Needs: pandoc, wkhtmltopdf.
"""

import json
import pathlib
import subprocess
import sys

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE / "src"))

import misc  # noqa: E402
import ops  # noqa: E402
import policy  # noqa: E402
import product  # noqa: E402

VALID_GROUPS = {"everyone", "engineering", "security", "hr", "leadership"}
CSS = "body{font-family:Helvetica,Arial,sans-serif;max-width:780px;margin:32px auto;line-height:1.45}" \
      "table{border-collapse:collapse}td,th{border:1px solid #999;padding:4px 8px}"


def render(doc, out_dir):
    fmt = doc["fmt"]
    base = out_dir / doc["id"]
    if fmt == "md":
        path = base.with_suffix(".md")
        path.write_text(doc["body"])
        return path
    html = subprocess.run(
        ["pandoc", "-f", "gfm", "-t", "html5", "--standalone", "--metadata", f"title={doc['title']}",
         "--metadata", "pagetitle=" + doc["title"], "-V", f"header-includes=<style>{CSS}</style>"],
        input=doc["body"], capture_output=True, text=True, check=True).stdout
    if fmt == "html":
        path = base.with_suffix(".html")
        path.write_text(html)
        return path
    if fmt == "pdf":
        path = base.with_suffix(".pdf")
        tmp = base.with_suffix(".tmp.html")
        tmp.write_text(html)
        subprocess.run(["wkhtmltopdf", "--quiet", str(tmp), str(path)], check=True)
        tmp.unlink()
        return path
    raise ValueError(f"{doc['id']}: unknown format {fmt}")


def main():
    docs = product.DOCS + ops.DOCS + policy.DOCS + misc.DOCS
    ids = [d["id"] for d in docs]
    dupes = {i for i in ids if ids.count(i) > 1}
    if dupes:
        sys.exit(f"duplicate ids: {sorted(dupes)}")
    out = HERE / "corpus"
    out.mkdir(exist_ok=True)
    for old in out.iterdir():
        old.unlink()
    manifest = []
    for d in docs:
        bad = set(d["groups"]) - VALID_GROUPS
        if bad:
            sys.exit(f"{d['id']}: unknown groups {bad}")
        path = render(d, out)
        manifest.append({
            "id": d["id"], "title": d["title"], "file": f"corpus/{path.name}", "format": d["fmt"],
            "groups": d["groups"], "date": d["date"], "status": d.get("status", "current"),
            "injection": d.get("injection", False),
        })
    with open(HERE / "manifest.jsonl", "w") as f:
        for m in manifest:
            f.write(json.dumps(m) + "\n")
    by_fmt = {}
    for m in manifest:
        by_fmt[m["format"]] = by_fmt.get(m["format"], 0) + 1
    print(f"{len(manifest)} documents: {by_fmt}")


if __name__ == "__main__":
    main()
