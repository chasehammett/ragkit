# Runbook: BCN-1042 sync backlog exceeded

**Symptom:** a crew's device stops receiving new jobs; the dispatcher sees BCN-1042 when assigning.

**Cause:** the device has more than 5,000 unsynced operations, almost always queued photos on a device without Wi-Fi.

## Fix

1. Find the device in the admin console under Devices; check the queue size.
2. Ask the crew to connect to Wi-Fi. Most backlogs drain in under 10 minutes.
3. If the crew has no Wi-Fi, the tenant admin can enable **Sync photos on cellular** for that device for 24 hours.
4. If the queue does not move, collect logs from the app (Settings > Send diagnostics) and open a SEV3 with the Mobile team.

Do **not** clear the queue from the server side: queued signatures would be lost.
