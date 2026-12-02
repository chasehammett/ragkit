# Beacon API authentication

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
