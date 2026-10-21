---
id: "oauth-provider"
title: "OAuth2 Provider Integration"
status: "active"
tags:
  - "oauth"
  - "github"
  - "google"
created_at: 2026-10-21T14:00:00Z
updated_at: 2026-10-21T18:00:00Z
primary_agent: "claude-code"
parent_topic: "auth-system"
---
# OAuth2 Provider Integration

## 1. Goal & Requirements
- Implement GitHub and Google OAuth2 authorization code exchange.
- Generate application user session upon successful code verification.

## 2. Architectural Decisions (MADR)
### ADR-002: Server-Side State Verification via Redis
- **Context**: Prevent authorization code injection and CSRF login attacks.
- **Decision**: Generate cryptographically random 32-byte state tokens stored in Redis with 5-minute TTL.
- **Consequences**: Redis availability is required for OAuth login flows.

## 3. Current State & Discoveries
- [x] Registered OAuth App credentials in dev environment.
- [x] Implemented token exchange client struct in Go.
- [ ] Add Redis state check middleware.

## 4. Next Steps
- Write unit tests for expired state token failure.
- Connect token exchange response to user session creation.

## 5. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 14:15 | claude-code | Scaffolding for GitHub OAuth exchange struct |
