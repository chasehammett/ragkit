# Learn RAG with ragkit

**RAG from Zero**, a 12-lesson course built on this repository:
https://claude.ai/artifact/2Pfs3jdgTBB8X6smzBUgzi
(export it as Markdown, Word or PDF from the doc's Export menu).

Each lesson: the idea, a worked example by hand, the ragkit command,
a predict-then-check exercise, and drill cards.

1. The problem RAG solves
2. Text as vectors (embeddings, dot product, cosine)
3. Chunking
4. Vector search and indexes (exact, HNSW, pgvector)
5. Keyword search with BM25
6. Hybrid retrieval and fusion (RRF, convex)
7. Pre-retrieval: rewrite, multi-query, HyDE, RM3
8. Post-retrieval: score floors, per-document caps, MMR
9. Reranking with cross-encoders
10. Context assembly and abstention
11. Generation with citations
12. Evaluation: labels, metrics, significance, pre-registration

The measured results the lessons cite are in
[experiments/scifact](../../experiments/scifact).
