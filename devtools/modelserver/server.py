"""Local dev model server for ragkit.

Serves the same wire formats ragkit talks to in production, so the Go code
path is identical whether it points at this, vLLM, TEI, or Ollama:

  POST /v1/embeddings   OpenAI-compatible  {"model", "input": [...]}
  POST /rerank          TEI-compatible     {"query", "texts": [...]}
  POST /v1/rerank       Cohere/Jina/vLLM   {"model", "query", "documents": [...], "top_n"}
  POST /v1/chat/completions  OpenAI-compatible, only if LLM_MODEL is set (greedy decoding)

Dev only. In production, run TEI or vLLM instead.

  python3 -m venv .venv && .venv/bin/pip install -r requirements.txt   (or: make setup)
  DEVICE=auto|cpu|mps|cuda   (auto picks cuda, then Apple's mps, then cpu)
  EMBED_MODEL=BAAI/bge-small-en-v1.5 RERANK_MODEL=cross-encoder/ms-marco-MiniLM-L6-v2 \
    uvicorn server:app --port 8089
"""

import math
import os

from fastapi import FastAPI
from pydantic import BaseModel
from sentence_transformers import CrossEncoder, SentenceTransformer

EMBED_MODEL = os.environ.get("EMBED_MODEL", "BAAI/bge-small-en-v1.5")
RERANK_MODEL = os.environ.get("RERANK_MODEL", "cross-encoder/ms-marco-MiniLM-L6-v2")
MAX_LEN = int(os.environ.get("MAX_LEN", "512"))


def pick_device() -> str:
    want = os.environ.get("DEVICE", "auto")
    if want != "auto":
        return want
    import torch

    if torch.cuda.is_available():
        return "cuda"
    if getattr(torch.backends, "mps", None) and torch.backends.mps.is_available():
        return "mps"
    return "cpu"


DEVICE = pick_device()
print(f"modelserver: device={DEVICE} embed={EMBED_MODEL} rerank={RERANK_MODEL}", flush=True)

app = FastAPI()
embedder = SentenceTransformer(EMBED_MODEL, device=DEVICE)
embedder.max_seq_length = MAX_LEN
reranker = CrossEncoder(RERANK_MODEL, device=DEVICE, max_length=MAX_LEN)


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
    # CrossEncoder.predict returns raw logits for these models. Match TEI:
    # sigmoid unless raw_scores is requested.
    scores = reranker.predict([(req.query, t) for t in req.texts], batch_size=32)
    conv = (lambda x: float(x)) if req.raw_scores else (lambda x: 1 / (1 + math.exp(-float(x))))
    return [{"index": i, "score": conv(s)} for i, s in enumerate(scores)]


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


LLM_MODEL = os.environ.get("LLM_MODEL")
_llm = None


class ChatReq(BaseModel):
    model: str | None = None
    messages: list[dict]
    max_tokens: int | None = None
    temperature: float | None = None


@app.post("/v1/chat/completions")
def chat(req: ChatReq):
    global _llm
    if not LLM_MODEL:
        from fastapi import HTTPException

        raise HTTPException(404, "set LLM_MODEL to enable chat")
    import torch
    from transformers import AutoModelForCausalLM, AutoTokenizer

    if _llm is None:
        tok = AutoTokenizer.from_pretrained(LLM_MODEL)
        model = AutoModelForCausalLM.from_pretrained(LLM_MODEL, dtype=torch.float32).eval()
        _llm = (tok, model)
    tok, model = _llm
    x = tok.apply_chat_template(req.messages, add_generation_prompt=True, return_tensors="pt", return_dict=True)
    with torch.no_grad():
        y = model.generate(**x, max_new_tokens=req.max_tokens or 160, do_sample=False)
    text = tok.decode(y[0][x["input_ids"].shape[1]:], skip_special_tokens=True)
    return {"model": LLM_MODEL, "choices": [{"index": 0, "message": {"role": "assistant", "content": text}}]}
