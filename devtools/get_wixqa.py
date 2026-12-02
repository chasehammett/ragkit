#!/usr/bin/env python3
"""Download WixQA (MIT) from Hugging Face into data/wixqa/.

Usage: python3 devtools/get_wixqa.py [dest]   (default: data/wixqa)
Checks that every article a question cites exists in the knowledge base.
"""
import json
import os
import sys
import urllib.request

BASE = "https://huggingface.co/datasets/Wix/WixQA/resolve/main/"
FILES = [
    "wix_kb_corpus/wix_kb_corpus.jsonl",
    "wixqa_expertwritten/test.jsonl",
    "wixqa_simulated/test.jsonl",
    "wixqa_synthetic/test.jsonl",
]


def main():
    dest = sys.argv[1] if len(sys.argv) > 1 else "data/wixqa"
    for f in FILES:
        path = os.path.join(dest, f)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        if not os.path.exists(path):
            print("fetching", f)
            urllib.request.urlretrieve(BASE + f, path)
    kb = set()
    with open(os.path.join(dest, FILES[0])) as fh:
        for line in fh:
            kb.add(json.loads(line)["id"])
    for f in FILES[1:]:
        n = missing = 0
        with open(os.path.join(dest, f)) as fh:
            for line in fh:
                q = json.loads(line)
                n += 1
                missing += sum(a not in kb for a in q["article_ids"])
        print(f"{f}: {n} questions, {missing} missing article ids")
    print(f"knowledge base: {len(kb)} articles")


if __name__ == "__main__":
    main()
