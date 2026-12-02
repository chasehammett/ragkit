# WixQA experiments

Primary benchmark (see docs/PLAN.md, D1). Real Wix help-center knowledge base
(6,221 articles, 17,279 chunks) with human-written questions and answers.
MIT license; see DATA-LICENSE.md.

## Reproduce

    python3 devtools/get_wixqa.py                 # into data/wixqa/
    make devserver                                # bge-small + MiniLM on :8089
    RERANK_MODEL=BAAI/bge-reranker-base uvicorn ... --port 8090   # second reranker
    RAG_EMBED_URL=http://localhost:8089/v1 RAG_EMBED_PREFIX=bge ./bin/rag eval \
      --format wixqa --data data/wixqa --split dev --abstain=false \
      --config-file experiments/wixqa/baseline-configs.json --baseline dense \
      --rerankers minilm=http://localhost:8089,bge=http://localhost:8090 \
      --out experiments/wixqa/dev-baseline

Splits (fixed seed, in internal/eval/wixqa.go): dev = 200 Simulated + 100
ExpertWritten; test = the other 100 ExpertWritten, untouched until Phase 12.

## Phase 3 baseline (dev, 300 queries, embedder bge-small-en-v1.5)

| config | nDCG@10 | recall@10 | recall@20 | p50 latency |
|---|---:|---:|---:|---:|
| lexical (BM25) | 0.324 | 0.502 | 0.601 | 2 ms |
| dense | 0.527 | 0.749 | 0.838 | 98 ms |
| hybrid RRF k=60 | 0.510 | 0.744 | 0.814 | 10 ms |
| hybrid convex a=0.6 | **0.552** | 0.761 | 0.821 | 10 ms |
| convex + MiniLM rerank@20 | 0.536 | 0.762 | 0.821 | 2.6 s |
| convex + bge-reranker-base@20 | 0.536 | 0.765 | 0.821 | 17.9 s |

Full report with CIs, slices and misses: dev-baseline/report.md.

What it says:

1. Dense beats BM25 by a wide margin (+0.20 nDCG@10). Support tickets are
   phrased the way customers talk, not the way articles are titled.
2. Convex fusion is the best config (+0.025 over dense), but after Holm
   correction it is not significant (p = 0.076).
3. Neither reranker helps here (+0.008 and +0.009 over dense, p > 0.5),
   and bge-reranker-base costs 18 s per query on this CPU. Both rerankers
   are small, older models trained on web search (MS MARCO); Phase 7 tests
   stronger ones.
4. **The labels are sparse.** Each question cites 1.2 articles on average,
   and only 9% of top-10 results are judged (judged@10 = 0.088). Many
   "misses" return a sibling article that plausibly answers the question
   (e.g. "Wix Payments Verification Process" for a question labeled with
   "Guidelines for Uploading Documentation"). nDCG here is a lower bound,
   and differences between configs that reorder near-duplicates can be
   noise. Answer-level grading against the expert answers (Phase 9) is the
   check that does not depend on which article got the label.

Cross-check against the paper (Cohen et al., 2025): it reports no nDCG or
recall, only answer metrics and an LLM-judged context recall, so numbers
are not directly comparable. Its two directional findings reproduce here:
dense beats BM25, and Simulated is harder than ExpertWritten (ours: 0.510
vs 0.562 nDCG@10 for dense).
