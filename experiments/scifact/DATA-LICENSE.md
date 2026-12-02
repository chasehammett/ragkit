# Data license for this directory

The analysis, configs and write-ups in this directory are original work
under the repository's Apache-2.0 license, **except** the material derived
from the SciFact dataset's original AllenAI release, which remains under
[CC BY-NC 2.0](https://creativecommons.org/licenses/by-nc/2.0/)
(attribution, non-commercial):

- `dev/runs/qrels.txt`: relevance labels derived from the SciFact evidence annotations.
- `dev/runs/*.run`: rankings of SciFact claim and document IDs.
- `dev/report.md`, `dev/report-vs-convex.md`, `train/*.md`, `stages/*.md`:
  per-claim results; `dev/report.md` quotes claim text and abstract titles.
- Claim text quoted in `STAGES.md`, `RESULTS.md` and `PREREGISTRATION.md`.
- `dev/report-beir-labels.md` is scored against BEIR's SciFact labels,
  [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/).

Source: Wadden et al., "Fact or Fiction: Verifying Scientific Claims,"
EMNLP 2020; data from https://github.com/allenai/scifact. Changes: labels
were rebuilt from the evidence annotations as described in
PREREGISTRATION.md.
