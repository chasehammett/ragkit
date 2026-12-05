# Retrieval evaluation: wixqa-dev

30 judged queries, 6221 documents, 17279 chunks. Retrieval depth 50 chunks, deduped to documents. Significance: paired randomization test on ndcg@10 vs `convex-a0.6` (10000 permutations); CI is a 95% bootstrap.

| config | ndcg@10 | mrr@10 | recall@5 | recall@10 | recall@20 | judged@10 | served_recall@6 | served_ansrecall@6 | served_docs@6 | 95% CI | Δ vs base | p | p (Holm) | W/L/T | p50 | p95 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| convex-a0.6 | 0.4423 | 0.3887 | 0.5667 | 0.6167 | 0.7167 | 0.0700 | 0.5667 | 0.7222 | 4.8667 | [0.2962, 0.5819] | baseline | | | | 7ms | 9ms |
| convex-a0.6+minilm@20 | 0.4287 | 0.3665 | 0.5833 | 0.6333 | 0.7167 | 0.0700 | 0.6167 | 0.7306 | 4.8667 | [0.2893, 0.5647] | -0.0136 | 0.757 | 1.000 | 7/8/15 | 657ms | 1142ms |
| convex-a0.6+bge@20 | 0.4429 | 0.3775 | 0.5667 | 0.6833 | 0.7167 | 0.0767 | 0.5667 | 0.7218 | 4.9667 | [0.3107, 0.5717] | +0.0006 | 0.991 | 1.000 | 10/8/12 | 5195ms | 19404ms |

Latency is per query with the query embedding already cached, so configs are timed alike. Embedding a query costs p50 18ms, p95 22ms on top, for every config that uses dense retrieval.

Configs:

- `convex-a0.6`: hybrid cand=50 convex(alpha=0.60)
- `convex-a0.6+minilm@20`: hybrid cand=50 convex(alpha=0.60) + minilm@20
- `convex-a0.6+bge@20`: hybrid cand=50 convex(alpha=0.60) + bge@20

## ndcg@10 by slice

| config | wixqa_expertwritten (n=8) | wixqa_simulated (n=22) |
|---|---:|---:|
| convex-a0.6 | 0.2010 | 0.5301 |
| convex-a0.6+minilm@20 | 0.2065 | 0.5095 |
| convex-a0.6+bge@20 | 0.2366 | 0.5180 |

## Misses for best config `convex-a0.6+bge@20` (8 queries with ndcg@10 = 0)

- **ew-0082** What is the pricing for email marketing on Wix?
  - expected: 1403e3db0171995eea2a0db5b92dd93976f60c48784dbe752b45b337a386adf5 (Email Marketing: Creating a Campaign from Start to Finish); de6e96935f0b3321cf29416ec164482247b5035f1d2e12b36e203be8126ca8b8 (Email Marketing: Upgrading Your Email Marketing Plan)
  - got #1: ae3c99c14e9630bb708b1ee1dbabd899e50fd729d0234ace7d7e0c56e513b8bf (Email Marketing: Using Wix Email Marketing for Free)
- **ew-0165** I am inquiring about the steps to publish my website in the real world.
  - expected: 2a73ce56cfb6d899bd155abfa319d863360de062a21d82959a45463086aee274 (Wix Editor: Publishing Your Site)
  - got #1: aff981aa2d24b04bb5cbe543433ad2d400e3d97085bafd3b3cece3a3ff0d4463 (Step-by-Step Guide to Creating Your Wix Site and Online Business)
- **ew-0167** Im experiencing unwanted gaps at the bottom of my page when I publish it on the desktop version using the Wix Editor.
  - expected: 0585250f004dcd17b373021e5e3b007fe355250034fe47d554a98b3c448a5f06 (CMS: Troubleshooting Dynamic Pages Issues)
  - got #1: 21c80886fc0ad5a0111af4ff34c8ceb490538aaad0023beefe9febe5a623ca37 (Wix Editor: Fixing Spacing and Alignment Issues on Your Site)
- **ew-0182** How users can check my calendar on the website?
  - expected: bdcb95cf95836b146655fa214e21f1efbed7d11994679cba47d3b93230107c37 (Wix Editor: Adding a Calendar)
  - got #1: 57cd5034cb4384a84c657e35e18a5e42958927cdf743989b5a5e7687cdad4057 (Wix Bookings: Filtering Your Booking Calendar)
- **sim-0021** How can I cancel my premium subscriptions and request a refund for a renewal purchase?
  - expected: ac52db95f0cfec00e71b43d37c7428fb694f9bc262cd7f2770fe661de581c8be (Canceling a Wix Premium or Studio Plan)
  - got #1: 5641574289f2768293891471cfcc69b935623ef2723abd28fcb9dddf430ce5e8 (Requesting a Refund for a Premium or Studio Plan)
- **sim-0049** I have problems with my business email not being directed to my Gmail. How can I fix it?
  - expected: b04d70eee300e05d32a3690a44f947cdeb5bc389edf039bc8538873d2c5f5d01 (Resolving Email Issues); e6c75e305dee6a7b7c825546d563986086aee0ccf497b6adda458d53cd0ef1ef (Business Email: General Troubleshooting)
  - got #1: 6901a7efe919a3525570b0b7bc7c1b27a4af6c951353c2a6f1c2021fde88191e (Wix Events: Troubleshooting Missing Emails)
- **sim-0067** how to change search bar from tile to description
  - expected: f0f64c4ba9bdd2ebadc288ccb120418926fd81c27b5f3646d76b437bc74a7421 (Wix Stores: Adding and Optimizing a Search Box for Stores)
  - got #1: 7c6e910cec6cea0eeae0625ed57fcd0c996781be3043d4ba09e2ef5c7d72184e (Customizing Your Site Search Bar)
- **sim-0192** where can I find the directory of Wix partners by country location language
  - expected: c260289b0947792bce0e1eac376a70ecf0d3482c1cde01fa22d8f44e6f7c0ee0 (Hiring a Wix Professional)
  - got #1: 70aa333f30f8fc81365728e46b14e23f384dc8907d89a1f2cc1684d70a808d7e (Wix Studio: Getting Leads and Project Requests from the Wix Marketplac…)
