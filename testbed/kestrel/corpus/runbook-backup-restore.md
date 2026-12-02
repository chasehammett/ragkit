# Runbook: restoring from backup

## What we back up

- Full database backups nightly at **02:00 UTC**.
- WAL archiving every **5 minutes**, which allows point-in-time recovery.
- Backups are kept for **35 days**, encrypted, in the same residency region as the tenant data.

## Restoring a single tenant

Single-tenant restores go to a scratch cluster, never to production: `kr-restore tenant --tenant <id> --at <timestamp> --target scratch`. Export the tenant's rows and hand them to the tenant's admin; production is never rolled back for one tenant.

## Drills

Restore drills run quarterly. The last drill (September 2026) restored a full region in 2 hours 10 minutes.
