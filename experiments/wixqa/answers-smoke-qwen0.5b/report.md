# Answer evaluation: wixqa-dev

10 questions with reference answers. Config `hybrid cand=50 convex(alpha=0.60)`, generator `Qwen/Qwen2.5-0.5B-Instruct`.

| metric | mean | what it measures |
|---|---:|---|
| ans_ctx_recall | 0.780 | reference answer terms present in the context given to the model |
| ans_f1 | 0.123 | token F1 vs the expert answer (non-refusals only) |
| cite_relevant | 0.400 | cited sources from a labeled-relevant article |
| cite_valid | 1.000 | answers citing only sources that exist |
| cited | 0.500 | answers citing at least one source, or refusing |
| refused | 0.000 | answers saying the documents do not contain it |
