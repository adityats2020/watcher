---
id: tokyo-night-palette
title: Hyperion Tokyo Night Palette & Lipgloss Theme
status: active
tags:
    - theme
    - styling
    - lipgloss
    - ux
created_at: 2026-10-21T09:30:00Z
updated_at: 2026-10-21T18:15:00Z
primary_agent: antigravity-agy
parent_topic: ui-redesign
---
# Hyperion Tokyo Night Palette & Lipgloss Theme

This subtopic documents the visual identity, color tokens, and Lipgloss styling hierarchy for the Watcher TUI cockpit.

## 1. Goal & Requirements
- Vibrant Tokyo Night dark aesthetic with high-contrast pastel accents.
- Seamless light terminal fallback via `lipgloss.AdaptiveColor`.
- Distinct visual status badges: Emerald Active (`#10B981`), Amber Pending (`#F59E0B`), Slate Archived (`#64748B`).

## 2. Architectural Decisions (MADR)
### ADR-010: Adaptive Semantic Tokens
- **Context**: Hardcoded ANSI color codes look illegible on solarized light or high-contrast terminal emulators.
- **Decision**: Define every color as an `AdaptiveColor{Light: "...", Dark: "..."}` semantic token inside `internal/ui/theme/theme.go`.
- **Consequences**: Theme automatically responds to terminal background detection with zero runtime configuration.

## 3. Current State & Discoveries
- [x] Defined primary brand violet (`#7C3AED`) and electric cyan (`#06B6D4`).
- [x] Styled active and inactive panel borders with rounded glyphs.
- [x] Verified contrast ratios on Windows Terminal, Ghostty, Alacritty, and iTerm2.

## 4. Checkpoint History
| Checkpoint | Timestamp | Agent | Summary |
| :--- | :--- | :--- | :--- |
| `chk-01` | 2026-10-21 09:45 | antigravity-agy | Defined color constants and AdaptiveColor theme tokens |
| `chk-02` | 2026-10-21 18:15 | claude-code | Validated border rendering across light and dark terminals |
