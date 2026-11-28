# 0003: Short-lived JWT access tokens with database-backed refresh tokens

Date: 2026-11-27

## Context

The dashboard needs to stay logged in across requests and browser restarts. The main options:

- **Server sessions:** a random session id in a cookie, looked up in the database on every request. Easy to revoke; a database hit per request.
- **Long-lived JWTs:** no database lookup, but impossible to revoke before expiry.
- **Short JWT plus refresh token:** a combination of both.

Later phases add more services (Phase 3) that should verify a user without calling the API's database, which favours a signed token.

## Decision

- **Access token:** a JWT signed with HS256 using `JWT_SECRET` (at least 32 bytes), valid for 15 minutes. Claims: `iss`, `sub` (user id), `iat`, `exp`. The dashboard keeps it in memory and sends it as `Authorization: Bearer`. Only HS256 is accepted when parsing.
- **Refresh token:** 32 bytes from `crypto/rand`, valid for 30 days, sent as an `HttpOnly`, `Secure`, `SameSite=Strict` cookie. Only its SHA-256 hash is stored, in `refresh_tokens`, so it can be revoked.
- **Login doesn't reveal which emails exist:** the same 401 response for an unknown email or a wrong password, with equal timing (a dummy bcrypt comparison for unknown emails).
- Passwords are hashed with bcrypt, cost 12, and limited to 72 bytes.

## Consequences

- Most requests are verified without touching the database.
- A leaked access token works for at most 15 minutes; refresh tokens can be revoked at logout.
- The dashboard must refresh the access token before or when it expires (`POST /auth/refresh`, chunk 6), and refresh tokens should be rotated on each use so a stolen one is detected.
- `JWT_SECRET` must be set in every environment. Rotating it logs everyone out until key rotation with key ids is added (planned in Phase 2, cryptography deep dive).
- HS256 means every service that verifies tokens shares the secret. If that becomes a problem in Phase 3, switch to an asymmetric algorithm (EdDSA or RS256) so services only hold the public key.
