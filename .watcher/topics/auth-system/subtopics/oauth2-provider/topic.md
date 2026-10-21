---
id: oauth2-provider
title: OAuth2 Social Auth (GitHub & Google)
status: active
tags:
    - security
    - oauth2
    - github
    - google
created_at: 2026-10-21T11:00:00Z
updated_at: 2026-10-21T16:00:00Z
primary_agent: claude-code
parent_topic: auth-system
---
# OAuth2 Social Auth (GitHub & Google)

This subtopic tracks the implementation of third-party OAuth2 authentication providers.

## 1. Goal & Requirements
- Support GitHub OAuth2 flow with CSRF state verification.
- Support Google OpenID Connect flow.
- Seamlessly associate OAuth identities with existing local user accounts.

## 2. Architectural Decisions (MADR)
### ADR-005: State Parameter Signing via HMAC
- **Context**: OAuth2 flows without cryptographically bound state parameters are susceptible to login CSRF attacks.
- **Decision**: Sign state cookies using HMAC-SHA256 with a 10-minute expiry nonce.
- **Consequences**: Prevents attacker-injected OAuth callbacks.

## 3. Current State & Discoveries
- [x] GitHub OAuth client registration and exchange endpoints.
- [ ] Google OIDC discovery endpoint integration.
- [ ] Account linking conflict resolution UI.

## 4. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 11:30 | claude-code | Scaffolded GitHub OAuth exchange route and callback |
| `chk-02` | 2026-10-21 16:00 | claude-code | Implemented HMAC state cookie verification |
