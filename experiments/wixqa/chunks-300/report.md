# Retrieval evaluation: wixqa-dev

300 judged queries, 6221 documents, 12539 chunks. Retrieval depth 50 chunks, deduped to documents. Significance: paired randomization test on ndcg@10 vs `dense` (10000 permutations); CI is a 95% bootstrap.

| config | ndcg@10 | mrr@10 | recall@5 | recall@10 | recall@20 | judged@10 | served_recall@6 | served_ansrecall@6 | served_docs@6 | 95% CI | Δ vs base | p | p (Holm) | W/L/T | p50 | p95 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| lexical | 0.3236 | 0.2840 | 0.3717 | 0.5039 | 0.6067 | 0.0587 | 0.3911 | 0.7476 | 5.4333 | [0.2854, 0.3624] | -0.2215 | <0.001 | <0.001 | 59/163/78 | 1ms | 3ms |
| dense | 0.5451 | 0.5034 | 0.6400 | 0.7461 | 0.8328 | 0.0853 | 0.6406 | 0.7661 | 4.8833 | [0.5039, 0.5858] | baseline | | | | 3ms | 5ms |
| convex-a0.6 | 0.5607 | 0.5119 | 0.6656 | 0.7756 | 0.8517 | 0.0890 | 0.6539 | 0.7760 | 4.9267 | [0.5204, 0.5997] | +0.0156 | 0.170 | 0.170 | 62/73/165 | 8ms | 12ms |

Latency is per query with the query embedding already cached, so configs are timed alike. Embedding a query costs p50 22ms, p95 31ms on top, for every config that uses dense retrieval.

Configs:

- `lexical`: lexical cand=50
- `dense`: dense cand=50
- `convex-a0.6`: hybrid cand=50 convex(alpha=0.60)

## ndcg@10 by slice

| config | wixqa_expertwritten (n=100) | wixqa_simulated (n=200) |
|---|---:|---:|
| lexical | 0.3775 | 0.2967 |
| dense | 0.5601 | 0.5376 |
| convex-a0.6 | 0.5798 | 0.5511 |

## Misses for best config `convex-a0.6` (55 queries with ndcg@10 = 0)

- **ew-0012** I have not received my payment in my bank account yet.
  - expected: 04997ca3b0a1736557e6895e2eecc51ccd581a1982afa647b5ebf835e68d4deb (Wix Payments: Failed Payout); 9dbf43e1a13c691c4ac016af067a723ca51613c639d878f7c556dd1a1fbc3018 (Receiving Your Payouts from Wix Payments)
  - got #1: b6c9353c04f2a5e3907ffad8c44109b18c32fbce3efd1a25a7ad0ea9897cb5e1 (Wix Payments: Understanding the Status of Your Account)
- **ew-0018** I need help with setting up two different emails on my website. One for receiving order invoices and the other for general inquiries. Im specifically looking fo…
  - expected: 8c2e56296ddb7b441238ff06cfa9b38204aca9e27371386689b1fa4643cdfbff (Google Workspace: Setting Up Additional Workspace Users from Wix)
  - got #1: 274d6e98ad9fb6507f3b060889c3bfb9b970ce889712802ff5253321c473b320 (Wix Stores: Receiving Confirmation Emails When Orders Are Placed)
- **ew-0028** How can I set up an automation for a clients birthday to send an email offering a free class?
  - expected: 0dc521e6f3cba224285bf32a1a21752313474992f3be4ac874a7b93ca2f7dda6 (Wix Automations: Creating a New Automation); 8fd246f6ccd03e386abc914642c48d78e1e434c6895b6e98f7c690eb18f3a5a1 (Wix Contacts: Creating a Segment); f3dbc14fb416feb03a8bcf6c1712d81cda4c6febe412e6acdfd8f471ed79adf8 (Request: Triggering Automations on Your Contacts' Birthdays)
  - got #1: a8f4e1f684d6917dd099098cf67e8c12a6e4f6ca4b00acf5ab5b852cf62174be (Wix Bookings: Sending Payment Requests to Clients Using Automations)
- **ew-0043** I want to know how to add or mark a certain item as low in stock in my Wix shoe store.
  - expected: c71c2c71e9442d4007e45716aa6e8f4826f19a00e850c8b742bd10aa6090a1e5 (Wix Stores: Managing Inventory Using the Wix App)
  - got #1: 4b0d39b1b924f1de650a14c78cf0c9af5734db5c051da69f52b97497689ea0f6 (Wix Stores: Setting How You Manage Inventory for a Product)
- **ew-0066** Im encountering an error with Wix Payments regarding region or currency.
  - expected: 88f6b5848f6f662d7fe9d69f2708f00c75067894320261c58578ad0ed732baa9 (Troubleshooting Issues for Accepting Payments); 9bf18dc24fbe1699beea4ea50fe1ac0ccdfe811623662cd87c6dd78ac9100d78 (About Wix Payments)
  - got #1: 0bd8c0f278240832809105c8b3f5df54fce623032bbc4657b017549c80739641 (Connecting PayU as a Payment Provider)
- **ew-0069** Im experiencing trouble with the website editor. Theres a stray logo on the published version that doesnt show up in the editor, making it impossible to correct…
  - expected: be8f488cde5a1ed4c46d21398144c082d689a03c700094b17d1c9ebb1ee6902e (Wix Editor: Unable to Select an Element)
  - got #1: dd6385654e2bc9cc5fcaf350bc944449291fa2377a61e06052035a2f0605c5b5 (Wix Editor: Differences in Live Site and Editor)
- **ew-0078** Im having trouble with my site not being indexed by Google. Ive checked that my site is published and not password protected, but its still not being indexed.
  - expected: 5fbc47de05f77213b05973a3ad35aa082c84b11e939a70914ed66ab02fc8b617 (Enabling Search Engines like Google to Index Your Site)
  - got #1: 59be6e01c77e5a8bdbdf3b5b01095fd33b34c22935b15bd08353f046492431b5 (Wix Site Inspection: Understanding Your Site Inspection Report)
- **ew-0082** What is the pricing for email marketing on Wix?
  - expected: 1403e3db0171995eea2a0db5b92dd93976f60c48784dbe752b45b337a386adf5 (Email Marketing: Creating a Campaign from Start to Finish); de6e96935f0b3321cf29416ec164482247b5035f1d2e12b36e203be8126ca8b8 (Email Marketing: Upgrading Your Email Marketing Plan)
  - got #1: 0e97f5f10257ccaf1227f07ec5bf799810905a46f8ce87e2ebca97cdd9ae1ebf (Wix Stores: Creating and Sending an Email Marketing Campaign)
- **ew-0113** I would like to know how to sell products on my site
  - expected: a513a215c1798f329293330cb5f5e975a18978954b5ee27d84441e029f900d51 (Wix Stores: About Wix Stores)
  - got #1: 8ca79010e150c6c3a069d4a6c8e9ceacbd358cf2c75fe6ec5bbd229de3881aae (Wix Retail POS Request: Selling Product Subscriptions)
- **ew-0114** User is inquiring about adding more menu titles to show in the header on their website.
  - expected: df9f74cf9a89d202a31987b14b341e2568b71e795d65c737c3cc7c8b1f19061a (Wix Editor: Adding and Setting Up Advanced Menus)
  - got #1: 22d44a6c6406c2801e5d01cff6822f171f2cc0e2b376257bd1983d33348cdac0 (Wix Editor: Adding a Site Title)
- **ew-0119** I need help adding new bank details to Wix Payments.
  - expected: 3b3edb8700d3099ded98be8cb0c41785b964f5fc4c21db11cd1c6f96250b8f51 (Wix Payments: Updating Your Account Settings); c8783e7cee11b09c015c396cebcd60a7c1c93a4be6d73383d41d11369527cde3 (Wix Payments: Guidelines for Uploading Documentation)
  - got #1: 3c320b202ff1f99736e929fd26fcd07567debe89ee52d76ef2cca0491240133e (Resolving Payment Issues for Wix Services)
- **ew-0139** I need help setting up an email for website messages to go to instead of mine.
  - expected: 63feacd4199e7305e277fb785d3ee7a86252a753036d619d4a940b4cc36d5f82 (Wix Inbox: Managing Your Notification Settings)
  - got #1: 5a8b62dfd2ee06d56080da294fac85679736ece0a9b77f9587803c2bb71cd79f (Google Workspace: Forwarding Emails From Your Business Email to Anothe…)
- **ew-0151** Im having trouble adding a page to the horizontal menu on my website.
  - expected: 76f467a6f07dedfe956e5c2587bdfbc6d1e75e955efafb23605310cb93b2a658 (Wix Editor: Adding a New Item to Your Site Menu)
  - got #1: ce004cb7b3e1144932e2086e4d7905666ab0e2bfa891f1e4942e12f215516a92 (Editor X: Adding Menus to Your Site)
- **ew-0163** Im using the Wix website editor and Im experiencing free space on the edges of my site on larger screens. I need to understand why this is happening and how to …
  - expected: 153d5a847abdb50f5a761f9051a4dd86544d59b3df8535dd1b0181fdad85b3ce (Wix Editor: Removing Horizontal Scroll Bars from Your Live Site)
  - got #1: 667dcd07658af8763c000216a85bc77ccf530a11271c1c29f60f836c18ff9175 (Wix Editor: White Spaces Appearing on Background)
- **ew-0167** Im experiencing unwanted gaps at the bottom of my page when I publish it on the desktop version using the Wix Editor.
  - expected: 0585250f004dcd17b373021e5e3b007fe355250034fe47d554a98b3c448a5f06 (CMS: Troubleshooting Dynamic Pages Issues)
  - got #1: fcb6dbe7f29b0f8e6ccf54ff1eb1331935ed5e1584e258dd8e94973effd8f77f (Wix Editor: Removing Gaps on Your Mobile Site)
...and 40 more (see JSON report).
