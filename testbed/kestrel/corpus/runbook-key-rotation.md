# Runbook: rotating token signing keys

The auth service signs access tokens with an RSA key. Keys rotate every **90 days**, on the first Tuesday of January, April, July and October.

## Steps

1. Generate and publish the new key: `kr-keys rotate --env prod`.
2. Confirm the JWKS endpoint (`https://auth.beacon.example/.well-known/jwks.json`) serves **both** keys.
3. Wait **24 hours** before retiring the old key, so tokens signed with it can expire naturally.
4. Retire: `kr-keys retire --env prod --kid <old key id>`.

Never retire the old key early: tokens last 60 minutes, but some customers cache the JWKS for up to 12 hours.
