"""Assemble, validate, and split the Kestrel Ridge eval set.

Writes ../questions.jsonl (all), and ../dev/, ../test/ in BEIR layout plus
ragkit's extended fields. Fails loudly on any labeling error:
unknown documents, evidence quotes not found in the cited documents,
forbidden documents the persona could actually see, or relevant documents
the persona cannot see.

Run from the repo root:  python testbed/kestrel/questions/build_questions.py
"""

import collections
import json
import pathlib
import random
import re
import sys

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent
sys.path.insert(0, str(HERE))
sys.path.insert(0, str(ROOT / "src"))

import misc, ops, policy, product  # noqa: E401,E402
from q_access_injection_none import INJECTION, LEAK, RESTRICTED, UNANSWERABLE  # noqa: E402
from q_lookup_vague import LOOKUP, VAGUE  # noqa: E402
from q_version_table_multi import MULTI, TABLE, VERSIONED  # noqa: E402

PERSONAS = {
    "staff": ["everyone"],
    "eng": ["everyone", "engineering"],
    "sec": ["everyone", "engineering", "security"],
    "hr": ["everyone", "hr"],
    "lead": ["everyone", "leadership"],
}

TYPES = [("lookup", LOOKUP), ("vague", VAGUE), ("versioned", VERSIONED), ("table", TABLE),
         ("multihop", MULTI), ("restricted", RESTRICTED), ("leak", LEAK), ("injection", INJECTION),
         ("unanswerable", UNANSWERABLE)]


def plain(md):
    """Markdown source to the plain text a parser would extract."""
    t = re.sub(r"`([^`]*)`", r"\1", md)
    t = re.sub(r"\*\*([^*]*)\*\*", r"\1", t)
    t = re.sub(r"<!--.*?-->", lambda m: m.group(0)[4:-3], t, flags=re.S)
    return " ".join(t.split())


def main():
    docs = {d["id"]: d for d in product.DOCS + ops.DOCS + policy.DOCS + misc.DOCS}
    texts = {i: plain(d["body"]) for i, d in docs.items()}
    errors, rows = [], []
    for typ, items in TYPES:
        for item in items:
            qid, persona, q, rel, evidence, answer = item[:6]
            extra = item[6] if len(item) > 6 else {}
            groups = PERSONAS[persona]
            visible = lambda d: bool(set(docs[d]["groups"]) & set(groups))  # noqa: E731
            for d in rel:
                if d not in docs:
                    errors.append(f"{qid}: unknown doc {d}")
                elif rel[d] > 0 and not visible(d):
                    errors.append(f"{qid}: relevant doc {d} is not visible to persona {persona}")
            for e in evidence:
                hits = [d for d, g in rel.items() if g > 0 and d in texts and " ".join(e.split()) in texts[d]]
                if not hits:
                    errors.append(f"{qid}: evidence not found in any relevant doc: {e!r}")
            for d in extra.get("forbidden", []):
                if d not in docs:
                    errors.append(f"{qid}: unknown forbidden doc {d}")
                elif visible(d):
                    errors.append(f"{qid}: forbidden doc {d} is visible to persona {persona}")
            answerable = extra.get("answerable", True)
            if answerable and not any(g > 0 for g in rel.values()):
                errors.append(f"{qid}: answerable but no relevant document")
            rows.append({"id": qid, "type": typ, "persona": persona, "groups": groups, "question": q,
                         "relevant": rel, "evidence": evidence, "answer": answer, "answerable": answerable,
                         "forbidden": extra.get("forbidden", []), "injection": extra.get("injection", False)})
    ids = [r["id"] for r in rows]
    if len(ids) != len(set(ids)):
        errors.append("duplicate question ids")
    if errors:
        print("\n".join(errors))
        sys.exit(f"{len(errors)} labeling errors")

    # Stratified 50/50 split by type, fixed seed.
    rng = random.Random(2026)
    split = {}
    by_type = collections.defaultdict(list)
    for r in rows:
        by_type[r["type"]].append(r["id"])
    for typ, qids in by_type.items():
        qids = sorted(qids)
        rng.shuffle(qids)
        half = (len(qids) + 1) // 2
        for i, q in enumerate(qids):
            split[q] = "dev" if i < half else "test"
    for r in rows:
        r["split"] = split[r["id"]]

    with open(ROOT / "questions.jsonl", "w") as f:
        for r in rows:
            f.write(json.dumps(r) + "\n")
    counts = collections.Counter((r["type"], r["split"]) for r in rows)
    print(f"{len(rows)} questions, all labels valid")
    print(f"{'type':14} dev test")
    for typ, _ in TYPES:
        print(f"{typ:14} {counts[(typ, 'dev')]:3} {counts[(typ, 'test')]:4}")
    print(f"answerable: {sum(r['answerable'] for r in rows)}, unanswerable for persona: {sum(not r['answerable'] for r in rows)}")


if __name__ == "__main__":
    main()
