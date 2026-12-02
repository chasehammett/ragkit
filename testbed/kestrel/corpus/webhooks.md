# Webhooks

Beacon sends webhooks when jobs change state: `job.created`, `job.assigned`, `job.started`, `job.completed`, `job.cancelled`.

## Verifying signatures

Every webhook carries an `X-Beacon-Signature` header: an HMAC-SHA256 of the raw request body using the endpoint's signing secret, hex-encoded. Compute it over the raw bytes before parsing the JSON. A mismatch on your side usually means the body was re-serialized; Beacon's own validator reports BCN-1063.

## Retries

If your endpoint does not return a 2xx within 10 seconds, Beacon retries **5 times** with exponential backoff: after 1, 2, 4, 8 and 16 minutes. After the fifth failure the event is dropped and appears in the admin console under Webhooks > Failed deliveries for 7 days, where it can be replayed.

## Rotating the signing secret

Since 5.6, an endpoint can have two signing secrets during rotation. Beacon signs with the newest and sends the older signature in `X-Beacon-Signature-Previous` for 24 hours.
