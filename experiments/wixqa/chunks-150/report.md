# Retrieval evaluation: wixqa-dev

300 judged queries, 6221 documents, 22015 chunks. Retrieval depth 50 chunks, deduped to documents. Significance: paired randomization test on ndcg@10 vs `dense` (10000 permutations); CI is a 95% bootstrap.

| config | ndcg@10 | mrr@10 | recall@5 | recall@10 | recall@20 | judged@10 | served_recall@6 | served_ansrecall@6 | served_docs@6 | 95% CI | Δ vs base | p | p (Holm) | W/L/T | p50 | p95 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| lexical | 0.3271 | 0.2800 | 0.3811 | 0.5117 | 0.6161 | 0.0583 | 0.3872 | 0.6584 | 5.2367 | [0.2884, 0.3668] | -0.1966 | <0.001 | <0.001 | 52/169/79 | 3ms | 6ms |
| dense | 0.5237 | 0.4684 | 0.6383 | 0.7483 | 0.8261 | 0.0867 | 0.6194 | 0.6948 | 4.5600 | [0.4836, 0.5652] | baseline | | | | 11ms | 17ms |
| convex-a0.6 | 0.5255 | 0.4669 | 0.6356 | 0.7544 | 0.8444 | 0.0873 | 0.6306 | 0.7013 | 4.6433 | [0.4856, 0.5653] | +0.0018 | 0.861 | 0.861 | 61/80/159 | 17ms | 27ms |

Latency is per query with the query embedding already cached, so configs are timed alike. Embedding a query costs p50 23ms, p95 33ms on top, for every config that uses dense retrieval.

Configs:

- `lexical`: lexical cand=50
- `dense`: dense cand=50
- `convex-a0.6`: hybrid cand=50 convex(alpha=0.60)

## ndcg@10 by slice

| config | wixqa_expertwritten (n=100) | wixqa_simulated (n=200) |
|---|---:|---:|
| lexical | 0.3829 | 0.2992 |
| dense | 0.5573 | 0.5069 |
| convex-a0.6 | 0.5763 | 0.5001 |

## Misses for best config `convex-a0.6` (61 queries with ndcg@10 = 0)

- **ew-0012** I have not received my payment in my bank account yet.
  - expected: 04997ca3b0a1736557e6895e2eecc51ccd581a1982afa647b5ebf835e68d4deb (Wix Payments: Failed Payout); 9dbf43e1a13c691c4ac016af067a723ca51613c639d878f7c556dd1a1fbc3018 (Receiving Your Payouts from Wix Payments)
  - got #1: e1ee076a41ed273f0ce91a7ac9e49567b333a58bb080fa5623c79075f58ffe28 (Connecting PaidBy Bank as a Payment Provider)
- **ew-0018** I need help with setting up two different emails on my website. One for receiving order invoices and the other for general inquiries. Im specifically looking fo…
  - expected: 8c2e56296ddb7b441238ff06cfa9b38204aca9e27371386689b1fa4643cdfbff (Google Workspace: Setting Up Additional Workspace Users from Wix)
  - got #1: 274d6e98ad9fb6507f3b060889c3bfb9b970ce889712802ff5253321c473b320 (Wix Stores: Receiving Confirmation Emails When Orders Are Placed)
- **ew-0035** How can I add delivery information to my product page?
  - expected: b4717557702f3383d3d4d7bf071c2ab5558b34fc62860d2879f9d48f86ec2de8 (Wix Stores: A Guide to Setting Up Shipping, Delivery, and Pickup)
  - got #1: 6697378ef837d9e6f7eea3e6c13f0e62ba98767c7c8ad136723e7d52b0211c87 (Wix Stores: Displaying Tax and Shipping Info with Product Prices)
- **ew-0049** I want to take the home page of my copy site and make it the home page on my current site.
  - expected: a58c7cf097e081353986990a4ed90f8045245be5295358d7e81a7475f1204e09 (Wix Editor: Copying and Pasting Elements and Pages to Another Site)
  - got #1: a223b8b0e540f2092dad20f684d23473ebfa03a86a60f505543dc9a262fab653 (Wix Editor: Changing Your Site's Home Page)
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
  - got #1: 0e97f5f10257ccaf1227f07ec5bf799810905a46f8ce87e2ebca97cdd9ae1ebf (Wix Stores: Creating and Sending an Email Marketing Campaign)
- **ew-0113** I would like to know how to sell products on my site
  - expected: a513a215c1798f329293330cb5f5e975a18978954b5ee27d84441e029f900d51 (Wix Stores: About Wix Stores)
  - got #1: 3dec532e992f98076ac901dce5d701b77b45261c14465c1e9d8e0deb95f24f04 (Wix Bookings: Selling Services as Products)
- **ew-0114** User is inquiring about adding more menu titles to show in the header on their website.
  - expected: df9f74cf9a89d202a31987b14b341e2568b71e795d65c737c3cc7c8b1f19061a (Wix Editor: Adding and Setting Up Advanced Menus)
  - got #1: 0d2f810dbb7d1b156844e2c28c3601d27b19a1261cdd0d407ad668e6ccd9b92f (Wix Editor: About Your Site's Header)
- **ew-0119** I need help adding new bank details to Wix Payments.
  - expected: 3b3edb8700d3099ded98be8cb0c41785b964f5fc4c21db11cd1c6f96250b8f51 (Wix Payments: Updating Your Account Settings); c8783e7cee11b09c015c396cebcd60a7c1c93a4be6d73383d41d11369527cde3 (Wix Payments: Guidelines for Uploading Documentation)
  - got #1: 04997ca3b0a1736557e6895e2eecc51ccd581a1982afa647b5ebf835e68d4deb (Wix Payments: Failed Payout)
- **ew-0151** Im having trouble adding a page to the horizontal menu on my website.
  - expected: 76f467a6f07dedfe956e5c2587bdfbc6d1e75e955efafb23605310cb93b2a658 (Wix Editor: Adding a New Item to Your Site Menu)
  - got #1: ce004cb7b3e1144932e2086e4d7905666ab0e2bfa891f1e4942e12f215516a92 (Editor X: Adding Menus to Your Site)
- **ew-0163** Im using the Wix website editor and Im experiencing free space on the edges of my site on larger screens. I need to understand why this is happening and how to …
  - expected: 153d5a847abdb50f5a761f9051a4dd86544d59b3df8535dd1b0181fdad85b3ce (Wix Editor: Removing Horizontal Scroll Bars from Your Live Site)
  - got #1: 667dcd07658af8763c000216a85bc77ccf530a11271c1c29f60f836c18ff9175 (Wix Editor: White Spaces Appearing on Background)
- **ew-0165** I am inquiring about the steps to publish my website in the real world.
  - expected: 2a73ce56cfb6d899bd155abfa319d863360de062a21d82959a45463086aee274 (Wix Editor: Publishing Your Site)
  - got #1: 998656662b2418f8c3c1671d1692ef6ab50d54bee12bbbb8c532eb564e26f3cf (Gaining Backlinks For Your Site)
- **ew-0167** Im experiencing unwanted gaps at the bottom of my page when I publish it on the desktop version using the Wix Editor.
  - expected: 0585250f004dcd17b373021e5e3b007fe355250034fe47d554a98b3c448a5f06 (CMS: Troubleshooting Dynamic Pages Issues)
  - got #1: fcb6dbe7f29b0f8e6ccf54ff1eb1331935ed5e1584e258dd8e94973effd8f77f (Wix Editor: Removing Gaps on Your Mobile Site)
...and 46 more (see JSON report).
