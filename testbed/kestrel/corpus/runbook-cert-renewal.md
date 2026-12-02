# Runbook: TLS certificate renewal

Public endpoints use 90-day certificates from the internal ACME service. Renewal is automatic at **30 days** before expiry.

The `CertExpirySoon` alert fires at 14 days remaining, meaning automatic renewal has already failed twice. Treat it as SEV2.

## Manual renewal

```
kr-certs renew --host <hostname> --force
```

Then confirm with `kr-certs status --host <hostname>`.

Added after INC-2025-007, when the webhook endpoint's certificate expired because the renewal job had been silently failing for six weeks.
