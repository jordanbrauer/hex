---
id: doc-2
title: Follow-ups and Ideas
type: other
created_date: '2026-12-04T20:48:00Z'
updated_date: '2026-12-21T19:54:00Z'
---
# Follow-ups

Subsystems not built yet, sorted by category. Decisions and ADRs land as each is picked up.

**Groomed 2026-12-21:** shipped rows removed (hex/session → TASK-225/226, hex/search → TASK-18, CSRF → TASK-226, static/SPA → TASK-37); the Auth section now reflects the accepted decision-30 / ADR-0037 auth stack.

## Deferred medium subsystems

| Package | What | Notes |
|---|---|---|
| `hex/mail` | Templated email with pluggable transports | Wraps `wneessen/go-mail`. SMTP, SES, sendgrid drivers as opt-in subpackages. |
| `hex/notify` | Multi-channel notification dispatcher (email/Slack/Discord/webhook) | Laravel Notifications equivalent. Composes hex/mail + hex/queue. |
| `hex/webhook` | Outbound HMAC-signed webhook delivery + inbound signature verification | Composes hex/queue (retry) + hex/hash (HMAC). |

## Web-adjacent (probably folds into hex/web)

- Rate-limit middleware (composes hex/ratelimit; auth/http login throttle exists, generic Echo middleware does not)
- JWT verify middleware (overlaps TASK-242 JWT/JWKS guard)
- Templating layout helpers (TASK-41)

## Auth (accepted stack, remaining adapters)

Auth/session landed under decision-30 / ADR-0037 (`hex/auth`, `hex/session`, `hex/crypt`, `hex/policy`, RBAC). Remaining deferred adapters are tracked in TASK-242 (API-key, JWT/JWKS, OAuth/OIDC) and TASK-243 (account lifecycle, 2FA, distributed throttle).

- `hex/password` — argon2id hashing already lives in `hex/hash`.

## Deferrable (opinionated / low reuse)

- PDF generation
- Payment integration (Stripe/Square)
- Full CMS/admin scaffolding
- WebSockets abstraction
- gRPC
- Secrets management (Vault/AWS Secrets Manager)
