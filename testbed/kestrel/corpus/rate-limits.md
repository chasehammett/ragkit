# Rate limits and quotas

## Per-client rate limit

Each API client may make **600 requests per minute**, with bursts of up to 100 requests in one second. Beyond that the API returns HTTP 429 with code BCN-1079 and a `Retry-After` header in seconds. Honor it; clients that keep retrying immediately are blocked for 10 minutes.

The bulk endpoints (bulk jobs, bulk attachments) have a separate limit of **60 requests per minute**.

## Monthly job quota

Each tenant has a monthly quota of work orders set by its plan: Standard 20,000, Premier 100,000, Government by contract. Creating jobs beyond the quota returns BCN-1071. Quotas reset at 00:00 UTC on the first day of each month. Reads never count against the quota.
