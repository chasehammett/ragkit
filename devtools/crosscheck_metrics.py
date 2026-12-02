"""Recompute ragkit's metrics with pytrec_eval (the reference BEIR uses) from
report.json's per-query rankings, and fail if any mean differs.

    pip install pytrec-eval-terrier
    python devtools/crosscheck_metrics.py data/scifact/qrels/test.tsv reports/scifact/report.json
"""

import csv
import json
import sys

import pytrec_eval

qrels_path, report_path = sys.argv[1], sys.argv[2]
qrels = {}
with open(qrels_path) as f:
    for row in csv.reader(f, delimiter="\t"):
        if row[0] == "query-id":
            continue
        qrels.setdefault(row[0], {})[row[1]] = int(row[2])

report = json.load(open(report_path))
ks = report["options"]["Ks"]
measures = {f"ndcg_cut.{','.join(map(str, ks))}", f"recall.{','.join(map(str, ks))}", f"map_cut.{','.join(map(str, ks))}"}
worst = 0.0
for cfg in report["configs"]:
    run = {q["qid"]: {d: 1.0 / (i + 1) for i, d in enumerate(q["ranked"])} for q in cfg["queries"]}
    ev = pytrec_eval.RelevanceEvaluator({q: qrels[q] for q in run}, measures)
    res = ev.evaluate(run)
    for k in ks:
        for ours, theirs in (("ndcg", "ndcg_cut"), ("recall", "recall"), ("map", "map_cut")):
            ref = sum(r[f"{theirs}_{k}"] for r in res.values()) / len(res)
            got = cfg["mean"][f"{ours}@{k}"]
            worst = max(worst, abs(ref - got))
            if abs(ref - got) > 1e-6:
                print(f"MISMATCH {cfg['name']} {ours}@{k}: ragkit={got:.6f} pytrec_eval={ref:.6f}")
print(f"checked {len(report['configs'])} configs x {len(ks)} cutoffs x 3 metrics; max abs diff {worst:.2e}")
sys.exit(1 if worst > 1e-6 else 0)
