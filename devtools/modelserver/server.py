"""Local dev model server for ragkit.

Serves the same wire formats ragkit talks to in production, so the Go code
path is identical whether it points at this, vLLM, TEI, or Ollama:

  POST /v1/embeddings   OpenAI-compatible  {"model", "input": [...]}
  POST /rerank          TEI-compatible     {"query", "texts": [...]}
  POST /v1/rerank       Cohere/Jina/vLLM   {"model", "query", "documents": [...], "top_n"}

Dev only. In production, run TEI or vLLM instead.

  pip install sentence-transformers fastapi uvicorn
  EMBED_MODEL=BAAI/bge-small-en-v1.5 RERANK_MODEL=cross-encoder/ms-marco-MiniLM-L6-v2 \
    uvicorn server:app --port 8089
"""

import os

from fastapi import FastAPI
from pydantic import BaseModel
from sentence_transformers import CrossEncoder, SentenceTransformer

EMBED_MODEL = os.environ.get("EMBED_MODEL", "BAAI/bge-small-en-v1.5")
RERANK_MODEL = os.environ.get("RERANK_MODEL", "cross-encoder/ms-marco-MiniLM-L6-v2")
MAX_LEN = int(os.environ.get("MAX_LEN", "512"))

app = FastAPI()
embedder = SentenceTransformer(EMBED_MODEL, device="cpu")
embedder.max_seq_length = MAX_LEN
reranker = CrossEncoder(RERANK_MODEL, device="cpu", max_length=MAX_LEN)


class EmbedReq(BaseModel):
    model: str | None = None
    input: list[str] | str


@app.post("/v1/embeddings")
def embeddings(req: EmbedReq):
    texts = [req.input] if isinstance(req.input, str) else req.input
    vecs = embedder.encode(texts, batch_size=32, normalize_embeddings=True)
    return {
        "object": "list",
        "model": EMBED_MODEL,
        "data": [{"object": "embedding", "index": i, "embedding": v.tolist()} for i, v in enumerate(vecs)],
    }


class TEIRerankReq(BaseModel):
    query: str
    texts: list[str]
    raw_scores: bool = False
    truncate: bool = True


@app.post("/rerank")
def rerank_tei(req: TEIRerankReq):
    scores = reranker.predict([(req.query, t) for t in req.texts], batch_size=32)
    return [{"index": i, "score": float(s)} for i, s in enumerate(scores)]


class CohereRerankReq(BaseModel):
    model: str | None = None
    query: str
    documents: list[str]
    top_n: int | None = None


@app.post("/v1/rerank")
def rerank_cohere(req: CohereRerankReq):
    scores = reranker.predict([(req.query, t) for t in req.documents], batch_size=32)
    results = sorted(
        ({"index": i, "relevance_score": float(s)} for i, s in enumerate(scores)),
        key=lambda r: r["relevance_score"],
        reverse=True,
    )
    if req.top_n:
        results = results[: req.top_n]
    return {"model": RERANK_MODEL, "results": results}
