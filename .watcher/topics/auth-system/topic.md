---
id: auth-system
title: Authentication & Authorization Overhaul
status: active
tags:
    - security
    - backend
    - oauth
created_at: 2026-10-21T10:00:00Z
updated_at: 2026-10-21T05:09:19.2842291Z
primary_agent: claude-code
---
# Authentication & Authorization Overhaul

## 1. Goal & Requirements
- Migrate legacy session authentication to JWT with HTTP-only refresh tokens.
- Add OAuth2 provider support (GitHub and Google login flows).
- Maintain 100% test coverage on authentication middleware.

## 2. Architectural Decisions (MADR)
### ADR-001: Token Storage in HttpOnly Cookies
- **Context**: LocalStorage is vulnerable to Cross-Site Scripting (XSS) attacks in modern single-page applications.
- **Decision**: Store short-lived access tokens (15m TTL) in memory and refresh tokens in `SameSite=Strict` `HttpOnly` encrypted cookies.
- **Consequences**: CSRF state parameter validation is required on all state-changing endpoints.

## 3. Current State & Discoveries
- [x] Database migration for `refresh_tokens` table completed.
- [x] Base JWT middleware implemented and verified.
- [ ] OAuth2 callback handlers for GitHub and Google.
- [ ] CSRF double-submit cookie verification.

## 4. Next Steps
- Implement GitHub OAuth2 exchange in `src/auth/oauth_github.go`.
- Write end-to-end integration tests for expired token exchange.

## 5. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 11:30 | system | Initial schema and token generation logic completed. |
| `chk-02` | 2026-10-21 15:45 | claude-code | Middleware error handling and test suite established. |
| `chk-03` | 2026-10-21 05:09 | test-suite | Verified token exchange logic |
