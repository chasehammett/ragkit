"""Download BEIR SciFact from Hugging Face into data/scifact in BEIR layout.

    pip install pyarrow
    python devtools/get_scifact.py
"""

import json
import pathlib
import urllib.request

import pyarrow.parquet as pq

BASE = "https://huggingface.co/datasets/BeIR"
out = pathlib.Path("data/scifact")
(out / "qrels").mkdir(parents=True, exist_ok=True)

for name in ("corpus", "queries"):
    tmp = out / f"{name}.parquet"
    urllib.request.urlretrieve(f"{BASE}/scifact/resolve/main/{name}/{name}-00000-of-00001.parquet", tmp)
    with open(out / f"{name}.jsonl", "w") as f:
        for row in pq.read_table(tmp).to_pylist():
            f.write(json.dumps(row) + "\n")
    tmp.unlink()

urllib.request.urlretrieve(f"{BASE}/scifact-qrels/resolve/main/test.tsv", out / "qrels" / "test.tsv")
print("wrote", out)
