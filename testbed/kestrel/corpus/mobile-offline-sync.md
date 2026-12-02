# Offline sync design

Beacon Mobile keeps working without a connection. Every change a crew makes (status, notes, photos, signatures) becomes an operation in a local queue. When the device reconnects, the queue syncs in order.

## Conflict rules

- Status changes: last writer wins by server-received time, except that `completed` is never overwritten by an earlier state.
- Notes: merged; both versions kept.
- Photos and signatures: append-only, never conflict.

## Backlog limit

If a device accumulates more than **5,000** unsynced operations, the server rejects new job assignments to that device with BCN-1042 until it drains the queue. Large photo queues are the usual cause. Devices sync photos only on Wi-Fi by default.

## Alerting

The `SyncBacklogHigh` alert fires when any device in a tenant passes 5,000 queued operations. Before 5.7 a bug made it fire at 500.
