# On-call handbook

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
