# Runbook: database failover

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
