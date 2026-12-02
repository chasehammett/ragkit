# Third-party licenses

ragkit's own code and documentation are licensed under Apache-2.0
([LICENSE](LICENSE)). This file lists everything else ragkit uses or
redistributes, with the license verified from its primary source
(the module's own LICENSE file, package metadata, or the model or dataset
card) on 2026-12-02.

## Compiled into the `rag` binary

| Module | Version | License |
|---|---|---|
| github.com/jackc/pgx/v5 | v5.13.0 | MIT |
| github.com/jackc/pgpassfile | v1.0.0 | MIT |
| github.com/jackc/pgservicefile | v0.0.0-20240606120523 | MIT |
| github.com/jackc/puddle/v2 | v2.2.3 | MIT |
| github.com/pgvector/pgvector-go | v0.4.1 | MIT |
| golang.org/x/sync | v0.22.0 | BSD-3-Clause |
| golang.org/x/text | v0.41.0 | BSD-3-Clause |

Modules that appear in go.sum but are only used by dependencies' tests are
not compiled into the binary. Regenerate this table with
`go list -deps -f '{{if .Module}}{{.Module.Path}}{{end}}' ./cmd/rag | sort -u`.

## Development tools (not redistributed)

Used by `devtools/` and installed by the developer with pip.

| Package | License |
|---|---|
| sentence-transformers | Apache-2.0 |
| transformers | Apache-2.0 |
| torch | BSD-3-Clause, with bundled components under Apache-2.0, MIT and others |
| fastapi | MIT |
| uvicorn | BSD-3-Clause |
| pyarrow | Apache-2.0 |
| ir-measures | Apache-2.0 |
| pytrec-eval-terrier | MIT |

## Models (downloaded at runtime, not redistributed)

| Model | Used for | License |
|---|---|---|
| [BAAI/bge-small-en-v1.5](https://huggingface.co/BAAI/bge-small-en-v1.5) | default embedder | MIT |
| [BAAI/bge-reranker-base](https://huggingface.co/BAAI/bge-reranker-base) | reranker | MIT |
| [cross-encoder/ms-marco-MiniLM-L6-v2](https://huggingface.co/cross-encoder/ms-marco-MiniLM-L6-v2) | reranker | Apache-2.0 |
| [Qwen/Qwen2.5-0.5B-Instruct](https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct) | local LLM for experiments | Apache-2.0 |

Check a model's license before using it in production; swapping models is a
configuration change, so this list changes with your deployment.

## Datasets

The datasets themselves are not in this repository; `devtools/get_scifact.py`
downloads them. Some committed files contain material derived from them
(labels, claim text, document titles). Those files are **not** covered by
Apache-2.0; they keep the dataset's license, as listed in the data notes
beside them.

| Dataset | License | Derived files |
|---|---|---|
| SciFact, original AllenAI release (Wadden et al., 2020) | [CC BY-NC 2.0](https://creativecommons.org/licenses/by-nc/2.0/) (non-commercial) | [experiments/scifact/DATA-LICENSE.md](experiments/scifact/DATA-LICENSE.md) |
| SciFact, BEIR version (Thakur et al., 2021) | [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) (share-alike) | [docs/benchmarks/DATA-LICENSE.md](docs/benchmarks/DATA-LICENSE.md) |
| WixQA (Cohen et al., 2025), [huggingface.co/datasets/Wix/WixQA](https://huggingface.co/datasets/Wix/WixQA) | MIT (dataset card) | [experiments/wixqa/DATA-LICENSE.md](experiments/wixqa/DATA-LICENSE.md) |

Citations:

- David Wadden, Shanchuan Lin, Kyle Lo, Lucy Lu Wang, Madeleine van Zuylen,
  Arman Cohan, Hannaneh Hajishirzi. "Fact or Fiction: Verifying Scientific
  Claims." EMNLP 2020.
- Nandan Thakur, Nils Reimers, Andreas Rücklé, Abhishek Srivastava, Iryna
  Gurevych. "BEIR: A Heterogeneous Benchmark for Zero-shot Evaluation of
  Information Retrieval Models." NeurIPS 2021 Datasets and Benchmarks.

**Practical consequence:** the non-commercial term applies to the files
derived from the AllenAI release. If ragkit becomes part of a commercial
product, ship the code (Apache-2.0) without `experiments/scifact/`, or get
legal review first. This note is not legal advice.
