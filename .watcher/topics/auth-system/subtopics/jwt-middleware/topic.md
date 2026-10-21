---
id: jwt-middleware
title: JWT Authentication & Refresh Token Rotation
status: active
tags:
    - jwt
    - security
    - auth
created_at: 2026-10-21T12:00:00Z
updated_at: 2026-10-21T17:00:00Z
primary_agent: claude-code
parent_topic: auth-system
---
# JWT Authentication & Refresh Token Rotation

This subtopic covers the design and implementation of JWT authentication middleware with rotating refresh tokens.

## 1. Goal & Requirements
- Issue short-lived access tokens (15 minutes) and rotating refresh tokens (7 days).
- Invalidate entire token families if a refresh token reuse attack is detected.
- Store refresh tokens in `HttpOnly`, `SameSite=Strict` secure cookies.

## 2. Architectural Decisions (MADR)
### ADR-009: Token Family Invalidation on Reuse Detection
- **Context**: If an attacker steals a refresh token, naive token rotation allows both legitimate user and attacker to refresh until expiration.
- **Decision**: Assign a `family_id` to every token chain. If an already-invalidated refresh token is submitted, immediately revoke all active tokens in that `family_id`.
- **Consequences**: Compromised sessions trigger immediate re-authentication across all user devices.

## 3. Current State & Discoveries
- [x] JWT claims schema with Ed25519 asymmetric signatures.
- [x] Middleware route protector for authenticated endpoints.
- [ ] Redis blacklist for immediate session revocation.

## 4. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 12:45 | claude-code | Implemented Ed25519 token signer and parser |
| `chk-02` | 2026-10-21 17:00 | antigravity-agy | Added token family rotation and reuse detection |
