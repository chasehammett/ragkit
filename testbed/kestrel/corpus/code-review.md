# Code review guidelines

- Production services need **two approvals**, at least one from the owning team.
- Keep pull requests under about **400 changed lines**; split larger changes.
- Every behavior change needs a test. Reviewers may block on missing tests.
- Review within **one business day** of being requested; if you can't, reassign.
- Secrets never go in code. The secret scanner blocks pushes containing `bcs_` client secrets.
