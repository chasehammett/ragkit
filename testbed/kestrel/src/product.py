"""Beacon product, API, and release documentation for Kestrel Ridge Systems (fictional)."""

EVERYONE = ["everyone"]
ENG = ["engineering"]

ERRORS = [
    ("BCN-1001", "invalid_token", 401, "The access token is missing, malformed, or expired.", "Request a new token with the client credentials flow. Tokens last 60 minutes."),
    ("BCN-1002", "insufficient_scope", 403, "The token lacks the scope the endpoint requires.", "Request a token with the scope listed for the endpoint, for example jobs:write."),
    ("BCN-1007", "client_secret_expired", 401, "The client secret is past its 90-day lifetime.", "Rotate the secret in the admin console under Integrations > Clients."),
    ("BCN-1013", "tenant_suspended", 403, "The tenant is suspended for billing or compliance reasons.", "Contact your Kestrel Ridge account manager. Support cannot lift a suspension."),
    ("BCN-1020", "validation_failed", 422, "One or more fields failed validation.", "The response body lists each failing field under errors[]."),
    ("BCN-1024", "job_not_found", 404, "No work order exists with that ID in this tenant.", "Check the tenant and the ID. IDs are not shared across tenants."),
    ("BCN-1031", "dispatch_window_closed", 409, "The job's dispatch window has already started.", "Reschedule the job or widen the window before assigning a crew."),
    ("BCN-1042", "sync_backlog_exceeded", 503, "A mobile device has more than 5,000 unsynced operations queued.", "The device must sync over Wi-Fi before new jobs are accepted. See the BCN-1042 runbook."),
    ("BCN-1049", "attachment_too_large", 413, "An attachment exceeds 25 MB.", "Compress the file or upload it through the bulk attachments endpoint, which accepts up to 250 MB."),
    ("BCN-1057", "crew_double_booked", 409, "The crew already holds an overlapping assignment.", "Pass allow_overlap=true only if the crew can split. Otherwise pick another crew."),
    ("BCN-1063", "webhook_signature_mismatch", 400, "The X-Beacon-Signature header does not match the payload.", "Recompute the HMAC-SHA256 over the raw body with the current signing secret."),
    ("BCN-1071", "tenant_over_quota", 429, "The tenant exceeded its monthly job quota.", "Quota resets on the first day of the month, UTC. Ask your account manager about a higher tier."),
    ("BCN-1079", "rate_limited", 429, "The client exceeded 600 requests per minute.", "Back off and honor the Retry-After header."),
    ("BCN-1088", "solver_timeout", 504, "The scheduling solver did not finish within 30 seconds.", "Reduce the batch to 500 jobs or fewer, or use the asynchronous solve endpoint."),
    ("BCN-1090", "data_residency_violation", 403, "The request would move data outside the tenant's residency region.", "Use the regional endpoint that matches the tenant (us-west or us-east)."),
    ("BCN-1095", "import_row_limit", 413, "A CSV import exceeds 50,000 rows.", "Split the file. See known issue KI-121."),
]


def error_reference():
    rows = "\n".join(
        f"| {code} | `{name}` | {status} | {meaning} | {fix} |" for code, name, status, meaning, fix in ERRORS
    )
    return f"""# Beacon API error code reference

Every Beacon API error returns a JSON body with `code`, `name`, `message` and `request_id`. Quote the `request_id` when you contact support.

| Code | Name | HTTP status | Meaning | What to do |
| --- | --- | --- | --- | --- |
{rows}

Codes in the BCN-10xx range are client-side or tenant conditions. Server faults use BCN-5xxx and are always safe to retry with backoff.
"""


RELEASES = [
    ("5.0", "2025-01-21", ["New scheduling solver with travel-time optimization", "API v2 becomes the default; v1 is deprecated"], ["Removed the legacy XML export"], "API v1 will stop working on 2025-12-31."),
    ("5.1", "2025-03-18", ["Crew skill tags for matching jobs to qualified crews", "Bulk attachments endpoint (up to 250 MB)"], ["Fixed a time zone bug in dispatch windows spanning daylight saving changes"], None),
    ("5.2", "2025-05-27", ["Offline mode for the Android app", "Webhook retries with exponential backoff"], ["Fixed duplicate notifications when a job was reassigned twice"], None),
    ("5.3", "2025-08-19", ["Solver now considers crew overtime limits"], ["Rolled back on 2025-08-22 after solver timeouts; re-released as 5.3.1 on 2025-08-29"], "See INC-2025-019."),
    ("5.4", "2025-11-11", ["Regional endpoints for data residency (us-west, us-east)", "Audit log export"], ["Fixed CSV import failing on files with a byte-order mark"], None),
    ("5.5", "2026-02-10", ["Passkey sign-in for the admin console", "Asynchronous solve endpoint for batches over 500 jobs"], ["Fixed map tiles failing to load behind some proxies"], "Admin console passkeys support the March 2026 password and MFA policy."),
    ("5.6", "2026-05-19", ["Route replay for completed jobs", "Webhook signing secret rotation without downtime"], ["Fixed BCN-1057 being returned for back-to-back jobs that touch but do not overlap"], None),
    ("5.7", "2026-09-15", ["AI-suggested crew assignments (opt-in, off by default)", "iOS offline mode reaches parity with Android"], ["Fixed sync backlog alerts firing at 500 operations instead of 5,000"], "AI suggestions never auto-assign; a dispatcher must confirm each one."),
]


def release_note(version, date, features, fixes, note):
    f = "\n".join(f"- {x}" for x in features)
    x = "\n".join(f"- {y}" for y in fixes)
    n = f"\n## Notes\n\n{note}\n" if note else ""
    return f"""# Beacon {version} release notes

Released {date}.

## New

{f}

## Fixed

{x}
{n}"""


DOCS = [
    dict(id="beacon-overview", title="What Beacon is", groups=EVERYONE, fmt="md", date="2026-09-20", body="""# What Beacon is

Beacon is Kestrel Ridge Systems' field-service scheduling platform. Utilities, public works departments and government agencies use it to plan work orders, dispatch crews and track jobs to completion.

## The pieces

- **Dispatcher console** (web): dispatchers create work orders, set dispatch windows and assign crews.
- **Scheduling solver**: proposes crew assignments that respect skills, travel time, overtime limits and dispatch windows.
- **Beacon Mobile** (iOS and Android): crews receive jobs, capture photos and signatures, and work offline.
- **Beacon API** (v2): customers integrate Beacon with their ERP, GIS and billing systems.

## Customers and hosting

Beacon is multi-tenant. Each customer is a tenant with its own data, users and quota. Tenants choose a residency region, us-west or us-east, and their data never leaves it. Government tenants run in the same regions with additional audit logging.

The current release is Beacon 5.7, released September 15, 2026.
"""),
    dict(id="api-auth", title="Beacon API authentication", groups=EVERYONE, fmt="md", date="2026-05-20", body="""# Beacon API authentication

The Beacon API uses the OAuth 2.0 client credentials flow. Every integration is a **client** with an ID and a secret, created by a tenant admin in the admin console under Integrations > Clients.

## Getting a token

POST the client ID and secret to `https://auth.beacon.example/oauth/token` with `grant_type=client_credentials` and the scopes you need. Access tokens expire after **60 minutes**. Request a new one; there are no refresh tokens for this flow.

## Scopes

| Scope | Grants |
| --- | --- |
| `jobs:read` | Read work orders and their history |
| `jobs:write` | Create, update and cancel work orders |
| `crews:read` | Read crews, skills and availability |
| `admin` | Manage users, clients and tenant settings |

Ask for the smallest set of scopes the integration needs. A token without the required scope gets BCN-1002.

## Secret lifetime

Client secrets expire **90 days** after creation. Admins get an email 14 days before expiry. An expired secret returns BCN-1007. Since Beacon 5.6, a client can hold two active secrets at once, so you can rotate without downtime: create the new secret, deploy it, then revoke the old one.
"""),
    dict(id="rate-limits", title="Beacon API rate limits and quotas", groups=EVERYONE, fmt="md", date="2026-02-12", body="""# Rate limits and quotas

## Per-client rate limit

Each API client may make **600 requests per minute**, with bursts of up to 100 requests in one second. Beyond that the API returns HTTP 429 with code BCN-1079 and a `Retry-After` header in seconds. Honor it; clients that keep retrying immediately are blocked for 10 minutes.

The bulk endpoints (bulk jobs, bulk attachments) have a separate limit of **60 requests per minute**.

## Monthly job quota

Each tenant has a monthly quota of work orders set by its plan: Standard 20,000, Premier 100,000, Government by contract. Creating jobs beyond the quota returns BCN-1071. Quotas reset at 00:00 UTC on the first day of each month. Reads never count against the quota.
"""),
    dict(id="webhooks", title="Beacon webhooks guide", groups=EVERYONE, fmt="md", date="2026-05-20", body="""# Webhooks

Beacon sends webhooks when jobs change state: `job.created`, `job.assigned`, `job.started`, `job.completed`, `job.cancelled`.

## Verifying signatures

Every webhook carries an `X-Beacon-Signature` header: an HMAC-SHA256 of the raw request body using the endpoint's signing secret, hex-encoded. Compute it over the raw bytes before parsing the JSON. A mismatch on your side usually means the body was re-serialized; Beacon's own validator reports BCN-1063.

## Retries

If your endpoint does not return a 2xx within 10 seconds, Beacon retries **5 times** with exponential backoff: after 1, 2, 4, 8 and 16 minutes. After the fifth failure the event is dropped and appears in the admin console under Webhooks > Failed deliveries for 7 days, where it can be replayed.

## Rotating the signing secret

Since 5.6, an endpoint can have two signing secrets during rotation. Beacon signs with the newest and sends the older signature in `X-Beacon-Signature-Previous` for 24 hours.
"""),
    dict(id="error-reference", title="Beacon API error code reference", groups=EVERYONE, fmt="html", date="2026-09-15", body=error_reference()),
    dict(id="solver-architecture", title="Scheduling solver architecture", groups=ENG, fmt="md", date="2026-06-02", body="""# Scheduling solver architecture

The solver turns a batch of unassigned work orders into proposed crew assignments.

## Pipeline

1. **Candidate generation**: for each job, crews with the required skill tags who are available in the dispatch window.
2. **Travel matrix**: drive times between job sites from the routing service, cached for 15 minutes.
3. **Optimization**: a constraint solver (OR-Tools CP-SAT) minimizes total travel time plus a penalty for overtime, subject to hard constraints: skills, windows, and no double booking.
4. **Explanation**: each proposal records why the chosen crew won, shown to dispatchers.

## Limits

Synchronous solves are capped at **30 seconds** and **500 jobs**; beyond either, the API returns BCN-1088. Larger batches go to the asynchronous solve endpoint (added in 5.5), which queues the job and calls back via webhook.

## Ownership

The Optimization team owns the solver. Pages for solver latency go to the Optimization on-call, not the Platform on-call.
"""),
    dict(id="mobile-offline-sync", title="Beacon Mobile offline sync design", groups=ENG, fmt="md", date="2026-09-16", body="""# Offline sync design

Beacon Mobile keeps working without a connection. Every change a crew makes (status, notes, photos, signatures) becomes an operation in a local queue. When the device reconnects, the queue syncs in order.

## Conflict rules

- Status changes: last writer wins by server-received time, except that `completed` is never overwritten by an earlier state.
- Notes: merged; both versions kept.
- Photos and signatures: append-only, never conflict.

## Backlog limit

If a device accumulates more than **5,000** unsynced operations, the server rejects new job assignments to that device with BCN-1042 until it drains the queue. Large photo queues are the usual cause. Devices sync photos only on Wi-Fi by default.

## Alerting

The `SyncBacklogHigh` alert fires when any device in a tenant passes 5,000 queued operations. Before 5.7 a bug made it fire at 500.
"""),
] + [
    dict(id=f"release-{v.replace('.', '-')}", title=f"Beacon {v} release notes", groups=EVERYONE, fmt="html", date=d,
         body=release_note(v, d, feats, fixes, note))
    for v, d, feats, fixes, note in RELEASES
]
