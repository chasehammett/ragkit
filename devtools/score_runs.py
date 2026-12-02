"""Independent check of a ragkit eval: score the TREC run files with
ir_measures (which delegates to pytrec_eval, the scorer BEIR uses) and
compare against the means ragkit reported. Reads only standard TREC files
plus report.json for the comparison; shares no code with ragkit.

    pip install ir-measures
    python devtools/score_runs.py reports/<run>/      # expects runs/*.run, runs/qrels.txt, report.json

Exits non-zero if any metric differs by more than 1e-6.
"""

import json
import pathlib
import sys

import ir_measures
from ir_measures import MRR, R, nDCG

root = pathlib.Path(sys.argv[1])
qrels = list(ir_measures.read_trec_qrels(str(root / "runs" / "qrels.txt")))
report = json.loads((root / "report.json").read_text())
measures = {"ndcg@10": nDCG @ 10, "recall@5": R @ 5, "recall@10": R @ 10, "recall@20": R @ 20, "mrr@10": MRR @ 10}

worst = 0.0
print(f"{'config':32} " + " ".join(f"{m:>10}" for m in measures))
for cfg in report["configs"]:
    tag = cfg["name"].replace(" ", "_").replace("/", "_").replace("\t", "_")
    run = list(ir_measures.read_trec_run(str(root / "runs" / f"{tag}.run")))
    # Queries that returned nothing are absent from the run; ir_measures would
    # skip them, so score per query and average over every judged query.
    per_query = {}
    for m in ir_measures.iter_calc(list(measures.values()), qrels, run):
        per_query.setdefault(str(m.measure), {})[m.query_id] = m.value
    n = report["queries"]
    row = []
    for name, meas in measures.items():
        theirs = sum(per_query.get(str(meas), {}).values()) / n
        ours = cfg["mean"][name]
        worst = max(worst, abs(theirs - ours))
        row.append(f"{theirs:10.4f}" + ("" if abs(theirs - ours) <= 1e-6 else f" (ragkit {ours:.4f})"))
    print(f"{cfg['name']:32} " + " ".join(row))
print(f"max |ir_measures - ragkit| = {worst:.2e}")
sys.exit(1 if worst > 1e-6 else 0)
