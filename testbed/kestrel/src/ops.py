"""Engineering operations: runbooks, on-call, deploys, incidents (fictional)."""

ENG = ["engineering"]
SEC = ["security"]

DOCS = [
    dict(id="oncall-handbook", title="On-call handbook", groups=ENG, fmt="md", date="2026-04-07", body="""# On-call handbook

## Rotations

Each team runs a weekly rotation with a primary and a secondary. Handoff is **Monday at 10:00 Mountain Time**. Platform, Mobile and Optimization each have their own rotation; Security has a separate 24x7 rotation.

## Severity levels

| Severity | Definition | Acknowledge within | Update cadence |
| --- | --- | --- | --- |
| SEV1 | Beacon unavailable or data loss for any tenant | 5 minutes | every 30 minutes |
| SEV2 | Major feature broken or a government tenant degraded | 15 minutes | every hour |
| SEV3 | Minor feature broken, workaround exists | next business day | daily |

## Escalation

If the primary has not acknowledged a page within the window, it goes to the secondary. If neither has acknowledged a SEV1 or SEV2 within **20 minutes**, PagerDuty escalates to the team's engineering manager. Declare SEV1 incidents in the #incident channel and start a timeline document immediately.

## Compensation

On-call engineers receive a $400 stipend per primary week and may take the following Monday off after any week with an overnight SEV1 page.
"""),
    dict(id="runbook-db-failover", title="Runbook: Beacon database failover", groups=ENG, fmt="md", date="2026-02-20", body="""# Runbook: database failover

Beacon's primary database is PostgreSQL 16 managed by Patroni, with one synchronous and one asynchronous replica per region.

## Targets

- Recovery time objective (RTO): **15 minutes**
- Recovery point objective (RPO): **1 minute**

## Before failing over

1. Confirm the primary is actually down: `patronictl list beacon-db`.
2. Check replica lag. **Never promote a replica lagging more than 60 seconds** unless the incident commander approves data loss. (Added after INC-2026-002.)

## Failover

```
patronictl failover beacon-db --candidate beacon-db-2 --force
```

`beacon-db-2` is the synchronous replica. After promotion, Patroni repoints the `beacon-db-rw` service; application pods reconnect within about 30 seconds.

## After

Rebuild the old primary as a replica with `patronictl reinit beacon-db beacon-db-1`, then confirm three healthy members.
"""),
    dict(id="runbook-key-rotation", title="Runbook: rotating token signing keys", groups=ENG, fmt="md", date="2026-03-02", body="""# Runbook: rotating token signing keys

The auth service signs access tokens with an RSA key. Keys rotate every **90 days**, on the first Tuesday of January, April, July and October.

## Steps

1. Generate and publish the new key: `kr-keys rotate --env prod`.
2. Confirm the JWKS endpoint (`https://auth.beacon.example/.well-known/jwks.json`) serves **both** keys.
3. Wait **24 hours** before retiring the old key, so tokens signed with it can expire naturally.
4. Retire: `kr-keys retire --env prod --kid <old key id>`.

Never retire the old key early: tokens last 60 minutes, but some customers cache the JWKS for up to 12 hours.
"""),
    dict(id="runbook-bcn-1042", title="Runbook: BCN-1042 sync backlog", groups=ENG, fmt="md", date="2026-09-16", body="""# Runbook: BCN-1042 sync backlog exceeded

**Symptom:** a crew's device stops receiving new jobs; the dispatcher sees BCN-1042 when assigning.

**Cause:** the device has more than 5,000 unsynced operations, almost always queued photos on a device without Wi-Fi.

## Fix

1. Find the device in the admin console under Devices; check the queue size.
2. Ask the crew to connect to Wi-Fi. Most backlogs drain in under 10 minutes.
3. If the crew has no Wi-Fi, the tenant admin can enable **Sync photos on cellular** for that device for 24 hours.
4. If the queue does not move, collect logs from the app (Settings > Send diagnostics) and open a SEV3 with the Mobile team.

Do **not** clear the queue from the server side: queued signatures would be lost.
"""),
    dict(id="runbook-cert-renewal", title="Runbook: TLS certificate renewal", groups=ENG, fmt="md", date="2025-04-01", body="""# Runbook: TLS certificate renewal

Public endpoints use 90-day certificates from the internal ACME service. Renewal is automatic at **30 days** before expiry.

The `CertExpirySoon` alert fires at 14 days remaining, meaning automatic renewal has already failed twice. Treat it as SEV2.

## Manual renewal

```
kr-certs renew --host <hostname> --force
```

Then confirm with `kr-certs status --host <hostname>`.

Added after INC-2025-007, when the webhook endpoint's certificate expired because the renewal job had been silently failing for six weeks.
"""),
    dict(id="runbook-backup-restore", title="Runbook: restoring from backup", groups=ENG, fmt="md", date="2026-01-10", body="""# Runbook: restoring from backup

## What we back up

- Full database backups nightly at **02:00 UTC**.
- WAL archiving every **5 minutes**, which allows point-in-time recovery.
- Backups are kept for **35 days**, encrypted, in the same residency region as the tenant data.

## Restoring a single tenant

Single-tenant restores go to a scratch cluster, never to production: `kr-restore tenant --tenant <id> --at <timestamp> --target scratch`. Export the tenant's rows and hand them to the tenant's admin; production is never rolled back for one tenant.

## Drills

Restore drills run quarterly. The last drill (September 2026) restored a full region in 2 hours 10 minutes.
"""),
    dict(id="deploy-process", title="Deploy process and release train", groups=ENG, fmt="md", date="2026-07-01", body="""# Deploy process

## Release train

Beacon releases ship on a **two-week train**, every other Tuesday. Hotfixes can ship any weekday before 15:00 Mountain Time with an engineering manager's approval.

## Change approval

Every production change needs **two approving reviews**, at least one from the team that owns the service. Database migrations also need an approval from the Platform team.

## Freeze

No deploys from **December 15 through January 2**, except SEV1 fixes approved by the VP of Engineering.

## Rollback

Every deploy is a container image; rollback is `kr-deploy rollback <service>`, which restores the previous image within about 3 minutes. Roll back first, investigate second.
"""),
    dict(id="feature-flags", title="Feature flag guide", groups=ENG, fmt="md", date="2026-03-15", body="""# Feature flags

Beacon uses the internal flag service, **Signal**. Every flag has an owner and an expiry date.

- Release flags must be removed within **90 days** of reaching 100% rollout.
- Ops flags (kill switches) may live indefinitely but are reviewed every quarter.
- Never use a flag to gate a security fix; ship the fix.

Create flags with `signal create <name> --owner <team> --expires <date>`. Flags past their expiry show up in the weekly cleanup report sent to each team.
"""),
    dict(id="inc-2024-031", title="Postmortem INC-2024-031: sync backlog during October storm", groups=ENG, fmt="md", date="2024-10-15", body="""# Postmortem INC-2024-031: sync backlog during the October storm

**Date:** 2024-10-08. **Severity:** SEV2. **Duration:** 4 hours 40 minutes.

## What happened

During a regional storm, three utility tenants dispatched 4x their normal job volume. The queue consumer that applies mobile sync operations stalled on a malformed photo and stopped processing. Devices accumulated backlogs and began returning BCN-1042.

## Root cause

The consumer had no dead-letter handling: one poison message blocked the partition.

## Fixes

- Poison messages now move to a dead-letter queue after 3 failed attempts.
- The consumer autoscales on queue depth (min 4, max 40 workers).
"""),
    dict(id="inc-2025-007", title="Postmortem INC-2025-007: expired webhook certificate", groups=ENG, fmt="md", date="2025-03-20", body="""# Postmortem INC-2025-007: expired webhook certificate

**Date:** 2025-03-14. **Severity:** SEV2. **Duration:** 3 hours 12 minutes.

## What happened

The TLS certificate for `hooks.beacon.example` expired. Customer webhook receivers rejected deliveries, and customers that validate signatures through our validator saw BCN-1063 errors.

## Root cause

The renewal job had failed every day for six weeks because of an expired ACME account key, and nothing alerted on renewal failures.

## Fixes

- Added the `CertExpirySoon` alert at 14 days remaining.
- Renewal job failures now page the Platform on-call.
- Wrote the certificate renewal runbook.
"""),
    dict(id="inc-2025-019", title="Postmortem INC-2025-019: solver timeouts after 5.3", groups=ENG, fmt="md", date="2025-08-28", body="""# Postmortem INC-2025-019: solver timeouts after Beacon 5.3

**Date:** 2025-08-22. **Severity:** SEV2. **Duration:** 6 hours 5 minutes (until rollback).

## What happened

Beacon 5.3 added overtime limits to the solver. For tenants with large crews, the new constraint made solves exceed 30 seconds, returning BCN-1088 to dispatchers during the morning rush.

## Root cause

The overtime constraint was added without a benchmark on the largest tenants' data.

## Fixes

- Rolled back 5.3 on 2025-08-22; shipped 5.3.1 on 2025-08-29 with the overtime constraint modeled more efficiently.
- Solver changes now must pass a benchmark on the 10 largest tenants before release.
- Later, 5.5 added the asynchronous solve endpoint for batches over 500 jobs.
"""),
    dict(id="inc-2026-002", title="Postmortem INC-2026-002: slow database failover", groups=ENG, fmt="md", date="2026-02-05", body="""# Postmortem INC-2026-002: slow database failover

**Date:** 2026-01-29. **Severity:** SEV1. **Duration:** 47 minutes.

## What happened

The us-east primary database host failed. The on-call engineer promoted `beacon-db-3`, the asynchronous replica, which was 9 minutes behind. Patroni refused to promote it without `--force`, and the engineer then had to stop and choose the synchronous replica instead. Total outage: 47 minutes against a 15-minute RTO. No data was lost.

## Root cause

The runbook did not say which replica to promote or how to check lag.

## Fixes

- Runbook now names `beacon-db-2` (synchronous) and forbids promoting a replica lagging over 60 seconds without the incident commander's approval.
- Failover drills added to the quarterly restore drill.
"""),
    dict(id="inc-2026-011", title="Postmortem INC-2026-011: exposed API credential", groups=ENG, fmt="md", date="2026-06-10", body="""# Postmortem INC-2026-011: exposed API credential

**Date:** 2026-06-03. **Severity:** SEV1 (security). **Duration:** 38 minutes from detection to revocation.

## Summary

An API client secret belonging to a customer tenant was found in a public code repository. The secret was revoked and the customer notified. Customer-identifying details, the access log review and the notification timeline are in the restricted security record SEC-2026-04, available to the Security team.

## Fixes

- Secret scanning on all Kestrel Ridge repositories, blocking pushes that contain Beacon client secrets.
- Beacon client secrets now carry a recognizable prefix (`bcs_`) so public scanners can detect them.
"""),
    dict(id="sec-2026-04", title="SEC-2026-04: security incident record (restricted)", groups=SEC, fmt="md", date="2026-06-12", body="""# SEC-2026-04: exposed client secret, restricted record

**Classification:** Security team only.

## Affected tenant

Harlow County Water (tenant ID t-4471). The secret belonged to their ERP integration client with scopes `jobs:read` and `jobs:write`.

## Exposure window

The secret was committed to a public repository by a contractor working for the customer on 2026-06-01 at 16:12 UTC and detected by our scanner on 2026-06-03 at 09:40 UTC. It was revoked at 10:18 UTC.

## Access review

Access logs show 14 API calls from two unfamiliar IP addresses during the window, all `GET /v2/jobs` (read-only). No writes. Roughly 1,900 work orders were readable, containing service addresses but no payment data.

## Notification

The customer's security contact was notified at 11:05 UTC on 2026-06-03. Legal determined no regulatory notification was required because no personal data beyond service addresses was exposed.
"""),
]
