# Feature flags

Beacon uses the internal flag service, **Signal**. Every flag has an owner and an expiry date.

- Release flags must be removed within **90 days** of reaching 100% rollout.
- Ops flags (kill switches) may live indefinitely but are reviewed every quarter.
- Never use a flag to gate a security fix; ship the fix.

Create flags with `signal create <name> --owner <team> --expires <date>`. Flags past their expiry show up in the weekly cleanup report sent to each team.
