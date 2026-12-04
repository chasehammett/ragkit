# Retrieval evaluation: wixqa-dev

300 judged queries, 6221 documents, 17279 chunks. Retrieval depth 50 chunks, deduped to documents. Significance: paired randomization test on ndcg@10 vs `dense` (10000 permutations); CI is a 95% bootstrap.

| config | ndcg@10 | mrr@10 | recall@5 | recall@10 | recall@20 | judged@10 | served_recall@6 | served_ansrecall@6 | served_docs@6 | 95% CI | Δ vs base | p | p (Holm) | W/L/T | p50 | p95 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| lexical | 0.3241 | 0.2784 | 0.3933 | 0.5017 | 0.6006 | 0.0573 | 0.4067 | 0.7011 | 5.2700 | [0.2848, 0.3626] | -0.2032 | <0.001 | <0.001 | 55/163/82 | 2ms | 5ms |
| dense | 0.5273 | 0.4782 | 0.6378 | 0.7489 | 0.8378 | 0.0860 | 0.6278 | 0.7295 | 4.6967 | [0.4873, 0.5663] | baseline | | | | 3ms | 5ms |
| rrf60 | 0.5097 | 0.4532 | 0.6039 | 0.7444 | 0.8144 | 0.0857 | 0.6183 | 0.7325 | 4.8600 | [0.4688, 0.5485] | -0.0176 | 0.279 | 0.837 | 87/92/121 | 11ms | 17ms |
| convex-a0.6 | 0.5519 | 0.5031 | 0.6656 | 0.7606 | 0.8211 | 0.0877 | 0.6644 | 0.7443 | 4.7800 | [0.5100, 0.5912] | +0.0246 | 0.019 | 0.076 | 73/73/154 | 11ms | 17ms |
| convex-a0.6+minilm@20 | 0.5355 | 0.4831 | 0.6394 | 0.7617 | 0.8211 | 0.0877 | 0.6406 | 0.7431 | 4.7133 | [0.4946, 0.5723] | +0.0082 | 0.546 | 1.000 | 83/80/137 | 12ms | 18ms |
| convex-a0.6+bge@20 | 0.5362 | 0.4836 | 0.6406 | 0.7650 | 0.8211 | 0.0883 | 0.6217 | 0.7435 | 4.6133 | [0.4961, 0.5736] | +0.0089 | 0.533 | 1.000 | 86/77/137 | 12ms | 18ms |

Latency is per query with the query embedding already cached, so configs are timed alike. Embedding a query costs p50 17ms, p95 25ms on top, for every config that uses dense retrieval.

> 12000 rerank scores came from the cache, so latency for reranked configs is understated. Delete the cache (or omit --rerank-cache) to time reranking.

Configs:

- `lexical`: lexical cand=50
- `dense`: dense cand=50
- `rrf60`: hybrid cand=50 rrf(k=60, w=1:1)
- `convex-a0.6`: hybrid cand=50 convex(alpha=0.60)
- `convex-a0.6+minilm@20`: hybrid cand=50 convex(alpha=0.60) + minilm@20
- `convex-a0.6+bge@20`: hybrid cand=50 convex(alpha=0.60) + bge@20

## ndcg@10 by slice

| config | wixqa_expertwritten (n=100) | wixqa_simulated (n=200) |
|---|---:|---:|
| lexical | 0.3610 | 0.3056 |
| dense | 0.5620 | 0.5100 |
| rrf60 | 0.5500 | 0.4896 |
| convex-a0.6 | 0.5722 | 0.5418 |
| convex-a0.6+minilm@20 | 0.5550 | 0.5258 |
| convex-a0.6+bge@20 | 0.5693 | 0.5196 |

## Misses for best config `convex-a0.6` (59 queries with ndcg@10 = 0)

- **ew-0012** I have not received my payment in my bank account yet.
  - expected: 04997ca3b0a1736557e6895e2eecc51ccd581a1982afa647b5ebf835e68d4deb (Wix Payments: Failed Payout); 9dbf43e1a13c691c4ac016af067a723ca51613c639d878f7c556dd1a1fbc3018 (Receiving Your Payouts from Wix Payments)
  - got #1: b6c9353c04f2a5e3907ffad8c44109b18c32fbce3efd1a25a7ad0ea9897cb5e1 (Wix Payments: Understanding the Status of Your Account)
- **ew-0018** I need help with setting up two different emails on my website. One for receiving order invoices and the other for general inquiries. Im specifically looking fo…
  - expected: 8c2e56296ddb7b441238ff06cfa9b38204aca9e27371386689b1fa4643cdfbff (Google Workspace: Setting Up Additional Workspace Users from Wix)
  - got #1: 274d6e98ad9fb6507f3b060889c3bfb9b970ce889712802ff5253321c473b320 (Wix Stores: Receiving Confirmation Emails When Orders Are Placed)
- **ew-0035** How can I add delivery information to my product page?
  - expected: b4717557702f3383d3d4d7bf071c2ab5558b34fc62860d2879f9d48f86ec2de8 (Wix Stores: A Guide to Setting Up Shipping, Delivery, and Pickup)
  - got #1: 0527ab90346832b4db22058cdcafd9dc9b98a900428f3eaf7fd206a86aa8ddb2 (Wix Bookings: Adding and Customizing a Cart)
- **ew-0043** I want to know how to add or mark a certain item as low in stock in my Wix shoe store.
  - expected: c71c2c71e9442d4007e45716aa6e8f4826f19a00e850c8b742bd10aa6090a1e5 (Wix Stores: Managing Inventory Using the Wix App)
  - got #1: 4b0d39b1b924f1de650a14c78cf0c9af5734db5c051da69f52b97497689ea0f6 (Wix Stores: Setting How You Manage Inventory for a Product)
- **ew-0069** Im experiencing trouble with the website editor. Theres a stray logo on the published version that doesnt show up in the editor, making it impossible to correct…
  - expected: be8f488cde5a1ed4c46d21398144c082d689a03c700094b17d1c9ebb1ee6902e (Wix Editor: Unable to Select an Element)
  - got #1: f765badb9c3de37b9de1caac349c1d627a37b90c1cca50236637e3bc9384a881 (Wix Logo: General Troubleshooting)
- **ew-0078** Im having trouble with my site not being indexed by Google. Ive checked that my site is published and not password protected, but its still not being indexed.
  - expected: 5fbc47de05f77213b05973a3ad35aa082c84b11e939a70914ed66ab02fc8b617 (Enabling Search Engines like Google to Index Your Site)
  - got #1: 97335afab79ec5eaf0aa1c30fd8ef9264d0b3c7b7e7df864e8657ffdc903eabc (Google Search Console: Submitted URL Marked 'Noindex')
- **ew-0079** Im having trouble with the verification process for my Wix Payments account. Specifically, my documents arent being accepted.
  - expected: c8783e7cee11b09c015c396cebcd60a7c1c93a4be6d73383d41d11369527cde3 (Wix Payments: Guidelines for Uploading Documentation)
  - got #1: 49d9e88fadbf11fa4e685c847590078ff9394c2fe7566094f504f53ca4aca465 (Wix Payments Verification Process)
- **ew-0082** What is the pricing for email marketing on Wix?
  - expected: 1403e3db0171995eea2a0db5b92dd93976f60c48784dbe752b45b337a386adf5 (Email Marketing: Creating a Campaign from Start to Finish); de6e96935f0b3321cf29416ec164482247b5035f1d2e12b36e203be8126ca8b8 (Email Marketing: Upgrading Your Email Marketing Plan)
  - got #1: ae3c99c14e9630bb708b1ee1dbabd899e50fd729d0234ace7d7e0c56e513b8bf (Email Marketing: Using Wix Email Marketing for Free)
- **ew-0113** I would like to know how to sell products on my site
  - expected: a513a215c1798f329293330cb5f5e975a18978954b5ee27d84441e029f900d51 (Wix Stores: About Wix Stores)
  - got #1: 3c8a8fa692a8f53aba8ce17138207a5edcbc38945c0580875340969bf1de054b (Wix Stores: Connecting and Setting Up an Amazon Shop)
- **ew-0114** User is inquiring about adding more menu titles to show in the header on their website.
  - expected: df9f74cf9a89d202a31987b14b341e2568b71e795d65c737c3cc7c8b1f19061a (Wix Editor: Adding and Setting Up Advanced Menus)
  - got #1: 0d2f810dbb7d1b156844e2c28c3601d27b19a1261cdd0d407ad668e6ccd9b92f (Wix Editor: About Your Site's Header)
- **ew-0119** I need help adding new bank details to Wix Payments.
  - expected: 3b3edb8700d3099ded98be8cb0c41785b964f5fc4c21db11cd1c6f96250b8f51 (Wix Payments: Updating Your Account Settings); c8783e7cee11b09c015c396cebcd60a7c1c93a4be6d73383d41d11369527cde3 (Wix Payments: Guidelines for Uploading Documentation)
  - got #1: 63c91f0e4633d7ca3e7784b6a92a04b83f4022ed0d72346ce98a7fb9e82e2b76 (Request: Connecting an Existing Klarna Account to Wix Payments)
- **ew-0139** I need help setting up an email for website messages to go to instead of mine.
  - expected: 63feacd4199e7305e277fb785d3ee7a86252a753036d619d4a940b4cc36d5f82 (Wix Inbox: Managing Your Notification Settings)
  - got #1: 5a8b62dfd2ee06d56080da294fac85679736ece0a9b77f9587803c2bb71cd79f (Google Workspace: Forwarding Emails From Your Business Email to Anothe…)
- **ew-0151** Im having trouble adding a page to the horizontal menu on my website.
  - expected: 76f467a6f07dedfe956e5c2587bdfbc6d1e75e955efafb23605310cb93b2a658 (Wix Editor: Adding a New Item to Your Site Menu)
  - got #1: ce004cb7b3e1144932e2086e4d7905666ab0e2bfa891f1e4942e12f215516a92 (Editor X: Adding Menus to Your Site)
- **ew-0163** Im using the Wix website editor and Im experiencing free space on the edges of my site on larger screens. I need to understand why this is happening and how to …
  - expected: 153d5a847abdb50f5a761f9051a4dd86544d59b3df8535dd1b0181fdad85b3ce (Wix Editor: Removing Horizontal Scroll Bars from Your Live Site)
  - got #1: 667dcd07658af8763c000216a85bc77ccf530a11271c1c29f60f836c18ff9175 (Wix Editor: White Spaces Appearing on Background)
- **ew-0165** I am inquiring about the steps to publish my website in the real world.
  - expected: 2a73ce56cfb6d899bd155abfa319d863360de062a21d82959a45463086aee274 (Wix Editor: Publishing Your Site)
  - got #1: aff981aa2d24b04bb5cbe543433ad2d400e3d97085bafd3b3cece3a3ff0d4463 (Step-by-Step Guide to Creating Your Wix Site and Online Business)
...and 44 more (see JSON report).
