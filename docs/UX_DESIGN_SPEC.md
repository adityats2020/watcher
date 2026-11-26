# `watcher` UX Design Specification & Visual Identity System
**Role**: Staff UX/TUI Product Designer  
**Tech Stack**: Go (`bubbletea` v1.x, `lipgloss` v1.x, `glamour` v0.8+, `bubbles` v0.20+)  
**Target Environment**: Cross-platform terminal (macOS Terminal/Ghostty/iTerm2, Linux Kitty/Alacritty, Windows Terminal/ConPTY, multiplexers `cmux`, `tmux`, `zellij`)

---

## 1. Executive Summary & Design Philosophy

`watcher` is designed as an **aesthetic, keyboard-first mission control** for AI-assisted software engineering. While modern AI coding agents (Claude Code, Codex CLI, Antigravity `agy`) excel at generative execution inside an ephemeral chat session, they suffer from context amnesia and fragmentation across branches.

`watcher` solves this by placing **Topics, Architectural Decisions (MADRs), and Evergreen Checkpoints** at the center of the developer's workflow.

### Core UX Principles
1. **"High-Glam Terminal Craftsmanship"**: Developer tools should feel as polished as Linear, Raycast, or Neovim. Using Lipgloss gradients, subtle rounded cards, intentional typography, and micro-animations transforms a utility into an inspiring daily driver.
2. **Zero-Latency Keyboard Flow**: 100% operable without a mouse (Vim keys `hjkl`, single-key triggers `s`, `n`, `/`, `Tab`, `Esc`), while still supporting click-and-scroll for trackpad users.
3. **Information Density with Breathing Room**: 2-pane asymmetric layout balancing hierarchical overview (Topic Tree) with high-fidelity rendered documentation (Glamour Markdown preview).
4. **Resilient Degradation**: TrueColor 24-bit RGB with adaptive light/dark themes by default, with automatic fallback to ANSI 256/16 colors and plain ASCII glyphs when running in minimal TTYs or legacy environments.

---

## 2. Visual Identity & Aesthetic System

### 2.1 Color Palette & Theme Engine (`lipgloss.AdaptiveColor`)

The design uses the **"Hyperion Dark"** default palette (inspired by Tokyo Night and Cyber-Pastel aesthetics), paired with a refined **"Paper Light"** alternative. Every token is defined through `lipgloss.AdaptiveColor` to ensure automatic dark/light terminal detection.

```
┌────────────────────────────────────────────────────────────────────────┐
│                        COLOR TOKEN PALETTE                             │
├───────────────────┬─────────────────────┬───────────────────┬──────────┤
│ Token Name        │ Dark Value (Hex)    │ Light Value (Hex) │ Role     │
├───────────────────┼─────────────────────┼───────────────────┼──────────┤
│ bg-canvas         │ #0B0E14 (Deep Void) │ #F8FAFC (Paper)   │ Backdrop │
│ bg-surface        │ #151921 (Slate Dark)│ #FFFFFF (Pure)    │ Cards/Box│
│ bg-surface-subtle │ #1E232F (Elevated)  │ #F1F5F9 (Muted)   │ ActiveRow│
│ fg-primary        │ #E2E8F0 (Crisp)     │ #0F172A (Ink)     │ Main Text│
│ fg-muted          │ #64748B (Slate Dim) │ #94A3B8 (Dim Ink) │ Metadata │
│ accent-primary    │ #7C3AED (Electric V)│ #6D28D9 (Royal V) │ Borders  │
│ accent-secondary  │ #06B6D4 (Cyan Neon) │ #0284C7 (Sky)     │ Brand/HL │
│ accent-gradient   │ #7C3AED -> #06B6D4  │ #6D28D9 -> #0284C7│ Headers  │
│ status-active     │ #10B981 (Emerald)   │ #059669 (Forest)  │ Active   │
│ status-paused     │ #F59E0B (Amber)     │ #D97706 (Warm)    │ Paused   │
│ status-archived   │ #64748B (Muted)     │ #94A3B8 (Gray)    │ Archived │
│ status-checkpoint │ #A855F7 (Purple)    │ #9333EA (Violet)  │ Checkpnt │
│ status-error      │ #EF4444 (Rose Neon) │ #DC2626 (Crimson) │ Error/Del│
└───────────────────┴─────────────────────┴───────────────────┴──────────┘
```

#### Lipgloss Style Tokens (Go Specification)
```go
package theme

import "github.com/charmbracelet/lipgloss"

var (
    // Base surfaces
    CanvasBg  = lipgloss.AdaptiveColor{Dark: "#0B0E14", Light: "#F8FAFC"}
    SurfaceBg = lipgloss.AdaptiveColor{Dark: "#151921", Light: "#FFFFFF"}
    ActiveRow = lipgloss.AdaptiveColor{Dark: "#1E232F", Light: "#E2E8F0"}

    // Accents
    PrimaryViolet = lipgloss.AdaptiveColor{Dark: "#7C3AED", Light: "#6D28D9"}
    ElectricCyan  = lipgloss.AdaptiveColor{Dark: "#06B6D4", Light: "#0284C7"}
    MintActive    = lipgloss.AdaptiveColor{Dark: "#10B981", Light: "#059669"}
    AmberPending  = lipgloss.AdaptiveColor{Dark: "#F59E0B", Light: "#D97706"}
    RoseDanger    = lipgloss.AdaptiveColor{Dark: "#EF4444", Light: "#DC2626"}
    SlateMuted    = lipgloss.AdaptiveColor{Dark: "#64748B", Light: "#94A3B8"}

    // Borders & Dividers
    BorderFocused = lipgloss.NewStyle().
        Border(lipgloss.RoundedBorder()).
        BorderForeground(PrimaryViolet).
        Padding(0, 1)

    BorderUnfocused = lipgloss.NewStyle().
        Border(lipgloss.RoundedBorder()).
        BorderForeground(lipgloss.AdaptiveColor{Dark: "#262E3D", Light: "#CBD5E1"}).
        Padding(0, 1)

    // Badges & Pills
    PillActive = lipgloss.NewStyle().
        Background(MintActive).
        Foreground(lipgloss.Color("#FFFFFF")).
        Bold(true).
        Padding(0, 1)

    PillPaused = lipgloss.NewStyle().
        Background(AmberPending).
        Foreground(lipgloss.Color("#000000")).
        Padding(0, 1)

    PillTag = lipgloss.NewStyle().
        Background(lipgloss.AdaptiveColor{Dark: "#1E2638", Light: "#E2E8F0"}).
        Foreground(ElectricCyan).
        Padding(0, 1)

    // Keycap Helper
    Keycap = lipgloss.NewStyle().
        Foreground(ElectricCyan).
        Bold(true)
)
```

---

### 2.2 Iconography System & Unicode Fallbacks

The TUI automatically inspects `$NERD_FONTS` or evaluates `watcher.yaml` configuration (`icon_set: nerd_fonts | unicode | ascii`).

| Concept | Nerd Font v3.x | Unicode Clean Fallback | ASCII Minimal |
| :--- | :--- | :--- | :--- |
| **Watcher Brand** | `󰈈 WATCHER` | `◈ WATCHER` | `[*] WATCHER` |
| **Active Topic** | `󰑮 active` | `● active` | `(*) active` |
| **Paused Topic** | `󰏤 paused` | `⏸ paused` | `(||) paused` |
| **Archived** | `󰋚 archived`| `◌ archived` | `(-) archived` |
| **Folder / Topic** | `󰉋 topic` | `📁 topic` | `[+] topic` |
| **Subtopic Leaf** | `󰉌 subtopic`| `↳ subtopic` | `|-> subtopic` |
| **Checkpoint** | `󰓼 chk` | `⚡ chk` | `[!] chk` |
| **Git Branch** | `󰊢 main` | `⎇ main` | `git:main` |
| **Agent: Claude** | `󰚩 Claude` | `🤖 Claude` | `[AI:Claude]` |
| **Agent: Codex** | `󰧑 Codex` | `🧠 Codex` | `[AI:Codex]` |
| **Agent: Antigravity**| `󰄛 agy` | `✦ agy` | `[AI:agy]` |
| **Search / Zoom** | `󰍉 search` | `🔍 search` | `/? search` |
| **Tag Badge** | `󰓹 tag` | `🏷️ tag` | `#tag` |

---

### 2.3 Screen Geometry & Responsive Layout Proportions

```
┌────────────────────────────────────────────────────────────────────────────────────────┐
│ TOP STATUS & BREADCRUMB BAR (1 row)                                                    │
├──────────────────────────┬─────────────────────────────────────────────────────────────┤
│                          │                                                             │
│                          │                                                             │
│  TOPIC HIERARCHY TREE    │  MARKDOWN KNOWLEDGE BASE PREVIEW                            │
│  (30% Width, min 32 cols)│  (70% Width, dynamic viewport)                              │
│                          │                                                             │
│  - Nested folder tree    │  - Sticky Document Header                                   │
│  - State indicators      │  - Glamour Rendered Markdown (ADR, Goals, State)            │
│  - Checkpoint counters   │  - Syntax-highlighted code blocks                           │
│  - Tag pills             │  - Interactive Checkpoint Timeline Cards                    │
│                          │                                                             │
├──────────────────────────┴─────────────────────────────────────────────────────────────┤
│ COMMAND BAR / QUICK SHORTCUTS & TOAST NOTIFICATION STRIP (2 rows)                      │
└────────────────────────────────────────────────────────────────────────────────────────┘
```

#### Breakpoint Rules:
- **Terminal Width ≥ 120 cols** (Standard): Split view (30% Tree, 70% Markdown Preview).
- **Terminal Width ≥ 160 cols** (Ultra-Wide): 3-column split view (22% Tree, 50% Markdown KB Preview, 28% Checkpoint / Session Inspector).
- **Terminal Width < 100 cols** (Compact): Full-width toggle view. Pressing `Tab` flips between the Topic List and the Knowledge Base Preview.
- **Terminal Height < 24 rows**: Bottom command bar simplifies to a single-line micro-legend.

---

## 3. Screen Mockups & UI Component Architecture

### 3.1 Primary Dashboard: Split Tree & Glamour Preview

```
◈ WATCHER  ~/projects/watcher  ❯ auth-system ❯ oauth-provider      ⎇ main [clean]   21:40
╭─ 📁 TOPICS (4) ────────────────────╮╭─ 📖 KNOWLEDGE BASE: auth-system/oauth-provider ────╮
│                                    ││ ╭────────────────────────────────────────────────╮ │
│ ▼ 󰉋 auth-system          ● [ACTIVE]││ │ 󰚩 Claude Code  ⚡ 3 Checkpoints  🏷️ #security #jwt│ │
│   │ 󰓼 3 chks  🏷️ #security #backend││ │ Last updated: 14 mins ago by @alex_k          │ │
│   ├─ 󰉌 session-storage   ● active  ││ ╰────────────────────────────────────────────────╯ │
│   └─ 󰉌 oauth-provider    ● active  ││                                                    │
│                                    ││ # OAuth2 Provider Integration                      │
│ ▶ 󰉋 query-optimizer      ⏸ paused  ││                                                    │
│   │ 󰓼 1 chk   🏷️ #database #perf   ││ ## 1. Goal & Requirements                          │
│                                    ││ - Support GitHub and Google OAuth2 login flows.     │
│ ▶ 󰉋 ui-redesign-bubble   ● active  ││ - Exchange provider code for HTTP-only JWT cookies.│
│   │ 󰓼 4 chks  🏷️ #tui #bubbletea   ││                                                    │
│                                    ││ ## 2. Architectural Decisions (MADR)               │
│ ▷ 󰉋 legacy-sync-v1       ◌ archive ││ ┌─ ADR-004: Server-Side State Parameter ─────────┐ │
│                                    ││ │ Status: 󰄬 ACCEPTED   Date: 2026-10-21          │ │
│                                    ││ │ Context: Mitigate CSRF vulnerability in OAuth. │ │
│                                    ││ │ Decision: Store encrypted state in Redis with  │ │
│                                    ││ │           a 5-minute TTL.                      │ │
│                                    ││ └────────────────────────────────────────────────┘ │
│                                    ││                                                    │
│                                    ││ ## 3. Current State & Discoveries                  │
│                                    ││ [x] Registered OAuth App credentials in dev env    │
│                                    ││ [x] Implemented token exchange client in Go        │
│                                    ││ [ ] Unit tests for expired state token failure     │
│                                    ││                                                    │
│                                    ││ [↓ Scroll for Checkpoints Timeline (3 total)]     │
╰────────────────────────────────────╯╰────────────────────────────────────────────────────╯
 [s] Launch Agent  [n] New Topic  [/] Search  [t] Tag  [c] Checkpoint  [a] Archive  [?] Help
```

---

### 3.2 Agent Launch Modal (`[s]` / `Enter`)

When pressing `[s]` or `Enter`, a centered modal with soft rounded borders and subtle drop-tint appears over the interface.

```
                    ┌────────────────────────────────────────────────────────┐
                    │               🚀 LAUNCH AI AGENT SESSION               │
                    │                                                        │
                    │ Target Topic:  auth-system/oauth-provider              │
                    │ Active Rules:  AGENTS.md + CLAUDE.md symlinked         │
                    ├────────────────────────────────────────────────────────┤
                    │ Choose coding agent to orchestrate:                    │
                    │                                                        │
                    │  ● [1] 󰚩 Claude Code (Anthropic CLI)        [Default] │
                    │        Command: claude --print                         │
                    │        Context: Injects active topic MADRs + state     │
                    │                                                        │
                    │    [2] 󰄛 Antigravity CLI (agy)                         │
                    │        Command: agy run --workspace .                  │
                    │        Context: Deep AST refactoring & subagents       │
                    │                                                        │
                    │    [3] 󰧑 OpenAI Codex CLI                              │
                    │        Command: codex exec                             │
                    │        Context: Autonomous test repair & batch tasks   │
                    │                                                        │
                    │    [4] 󰒓 Custom Command / Script                       │
                    │        Command: aider --model sonnet-3.7               │
                    ├────────────────────────────────────────────────────────┤
                    │ Execution Mode:                                        │
                    │  (*) New cmux/tmux Window    ( ) Foreground Handover   │
                    ├────────────────────────────────────────────────────────┤
                    │  [Enter] Confirm & Launch       [Esc] Cancel           │
                    └────────────────────────────────────────────────────────┘
```

#### Launch Modal Micro-Interaction:
1. Keys `1`, `2`, `3`, `4` instantly focus the agent card.
2. `Tab` toggles between the agent list and the **Execution Mode** selector.
3. Upon pressing `Enter`:
   - `watcher` writes the active topic banner to `AGENTS.md` and synchronizes symlinks.
   - If multiplexer mode: triggers socket command `cmux new-workspace --title "📌 [oauth-provider]"` or `tmux new-window`.
   - If foreground mode: terminal raw mode suspends gracefully (`tea.ExecProcess`), drops the user into the agent's interactive REPL, and upon exit automatically resumes `watcher`, triggers a file scan, and displays a checkpoint toast.

---

### 3.3 Interactive Search & Filter Modal (`[/]`)

```
  ┌────────────────────────────────────────────────────────────────────────────────────────┐
  │ 󰍉 Search Topics, Decisions & Knowledge Base                                            │
  │ > state parameter_____________________________________________ [Filters: 󰓹 All 󰄬 ]    │
  ├────────────────────────────────────────────────────────────────────────────────────────┤
  │ Scope: [Tab] (•) All   ( ) Topics   ( ) Decisions (MADRs)   ( ) Tags   ( ) Checkpoints │
  ├────────────────────────────────────────────────────────┬───────────────────────────────┤
  │ MATCHING RESULTS (3)                                   │ PREVIEW: ADR-004              │
  │                                                        │                               │
  │ 󰄬 ADR-004: Server-Side State Parameter                 │ File: auth-system/oauth.md    │
  │   auth-system ❯ oauth-provider · 2h ago                │                               │
  │                                                        │ Context:                      │
  │ 󰉌 session-storage                                      │ Mitigate CSRF vulnerability   │
  │   auth-system ❯ session-storage · "state param cookie" │ during OAuth redirect flow.   │
  │                                                        │                               │
  │ ⚡ chk-02: OAuth token exchange & state validation     │ Decision:                     │
  │   auth-system ❯ oauth-provider · yesterday             │ Store encrypted state token in│
  │                                                        │ Redis with 5-minute TTL.      │
  ├────────────────────────────────────────────────────────┴───────────────────────────────┤
  │ [↑/↓] Navigate    [Tab] Switch Scope    [Enter] Jump to Topic    [Esc] Dismiss         │
  └────────────────────────────────────────────────────────────────────────────────────────┘
```

#### Key Capabilities:
- **Instant fuzzy matching** on topic titles, subtopics, tags, and inline text in Markdown headings.
- Real-time side-by-side preview showing exactly where the query matched within the document before opening it.
- Direct jump (`Enter`) highlights the target heading in the Knowledge Base preview pane.

---

### 3.4 Checkpoint & Session Timeline Inspector

Pressing `[c]` or scrolling past the end of the markdown document smoothly reveals the **Checkpoint Timeline Cards**:

```
╭─ 󰓼 CHECKPOINT TIMELINE (3 total) ────────────────────────────────────────────────────────╮
│                                                                                          │
│  ◉ chk-03  Just now  by 󰚩 Claude Code                                    [Latest]       │
│  │ Summary: Completed GitHub OAuth2 token exchange handler & session cookie integration. │
│  │ Key Files: src/auth/oauth_github.go (+124 lines), src/auth/jwt.go (+18 lines)        │
│  │ Next Step: Add CSRF state parameter validation with Redis store.                      │
│  │                                                                                       │
│  ├── ◉ chk-02  Yesterday at 16:30  by 󰄛 Antigravity agy                                  │
│  │   Summary: Refactored JWT token claims parser to support multi-tenant issuer keys.   │
│  │   Key Files: src/auth/claims.go, src/auth/middleware_test.go                         │
│  │                                                                                       │
│  └── ◉ chk-01  2 days ago  by 󰧑 OpenAI Codex CLI                                         │
│      Summary: Initialized OAuth provider configuration struct and mock endpoints.        │
│                                                                                          │
│ [d] View Checkpoint Diff    [r] Rollback Context Pointers    [e] Export to Git Commit    │
╰──────────────────────────────────────────────────────────────────────────────────────────╯
```

---

### 3.5 Quick Help & Keymap Overlay (`[?]`)

```
  ┌──────────────────────────────────────────────────────────────────────────────┐
  │                         ⌨️ WATCHER KEYBOARD SHORTCUTS                        │
  ├───────────────────────────────┬──────────────────────────────────────────────┤
  │ NAVIGATION                    │ TOPIC MANAGEMENT                             │
  │   j / ↓       Move down       │   n           New Topic or Subtopic          │
  │   k / ↑       Move up         │   a           Archive / Unarchive topic      │
  │   h / ←       Collapse node   │   t           Edit tags                      │
  │   l / →       Expand node     │   e           Open topic.md in $EDITOR       │
  │   Tab         Toggle pane     │   d           Delete topic (with confirm)    │
  ├───────────────────────────────┼──────────────────────────────────────────────┤
  │ AI ORCHESTRATION              │ DISCOVERY & PREVIEW                          │
  │   s / Enter   Launch Agent    │   /           Fuzzy search everything        │
  │   c           Checkpoint view │   g / G       Top / bottom of preview        │
  │   p           Steer AGENTS.md │   Ctrl+u / d  Page up / down in preview      │
  │   q / Esc     Quit watcher    │   ?           Close this cheat sheet         │
  └───────────────────────────────┴──────────────────────────────────────────────┘
```

---

## 4. Micro-Interactions & Polish Details

### 4.1 Toast Notification Engine
Background hooks, symlink modifications, and session terminations report events via non-blocking toast popups in the bottom-right corner of the interface:

```
                                                  ╭──────────────────────────────╮
                                                  │ 󰄬 AGENTS.md Updated          │
                                                  │ Active topic -> oauth-prov.. │
                                                  ╰──────────────────────────────╯
```

- **Durations**:
  - Success (`󰄬` green): 2.5 seconds.
  - Warning (`⚠️` amber): 4 seconds.
  - Error (`󰅚` red): 6 seconds (or until dismissed with `Esc`).
- Queued in a FIFO channel inside the Bubbletea model; smoothly fades out.

### 4.2 Seamless Spinner States
When `watcher` executes background tasks (e.g., querying Git commit history, scanning `.watcher/` for new files, or verifying symlinks), an unobtrusive spinner appears inside the status bar:

```
◈ WATCHER  [⠋ Scanning .watcher/topics...]  ❯ auth-system ⎇ main
```

Using `bubbles/spinner.MiniDot` with an electric-cyan foreground gives immediate feedback without causing layout reflow or frame jitter.

### 4.3 Breadcrumb Bar Dynamic Truncation
When the terminal window is resized narrower, the breadcrumb bar dynamically collapses middle items with smart ellipsis (`…`):
- Wide (120 cols): `◈ WATCHER ~/projects/watcher ❯ auth-system ❯ oauth-provider ⎇ main`
- Medium (80 cols): `◈ WATCHER ❯ auth-system ❯ … ❯ oauth-provider ⎇ main`
- Narrow (60 cols): `◈ auth-system/oauth-provider ⎇ main`

---

## 5. Detailed User Stories (UX & Usability Perspective)

### User Story 1: "The Morning Kickoff (Context Rehydration in 3 Seconds)"
* **Actor**: Senior Software Engineer returning to a complex distributed auth refactor after the weekend.
* **Goal**: Understand where the AI left off without digging through terminal history or git logs.
* **Flow**:
  1. Opens terminal, types `watcher`.
  2. The TUI launches in <15ms. The last active topic `auth-system/oauth-provider` is automatically selected and highlighted with an emerald badge `● [ACTIVE]`.
  3. The right pane immediately renders the Glamour preview of `topic.md`. The user sees the sticky header: `"Last updated: Friday 17:30 by Claude Code (⚡ 3 Checkpoints)"`.
  4. Under `Current State & Discoveries`, checkboxes indicate that GitHub OAuth token exchange is complete, while `[ ] Unit tests for expired state token failure` remains unchecked.
  5. The user presses `s`, taps `Enter` (defaulting to Claude Code).
  6. Within 1 second, the agent spawns with the exact context pre-loaded via `AGENTS.md`.

### User Story 2: "The Multi-Agent Pivot (Claude to Antigravity `agy`)"
* **Actor**: Full-Stack Developer utilizing specialized models for different coding phases.
* **Goal**: Switch from a high-level API design session with Claude Code to deep AST refactoring and unit test generation using Antigravity `agy`.
* **Flow**:
  1. User finishes conceptual endpoint design in Claude Code and runs `/checkpoint`.
  2. Claude appends `ADR-004` and `chk-03` to `topic.md` and exits.
  3. `watcher` re-claims the terminal, catches the file change via fsnotify, and plays a subtle toast: `"⚡ New checkpoint chk-03 recorded"`.
  4. User presses `s` to open the Agent Launch Modal.
  5. User presses `2` to select `Antigravity CLI (agy)` and chooses `New cmux/tmux Window`.
  6. `watcher` updates `AGENTS.md` active topic pointer and launches `agy` in an adjacent tab named `📌 [oauth-provider]`.
  7. Antigravity reads the freshly recorded ADR-004 and starts generating the Go tests without asking the user repetitive clarifying questions.

### User Story 3: "Instant Architectural Retrieval (The 'Why Did We Do That?' Moment)"
* **Actor**: Tech Lead reviewing a PR, wondering why session tokens are stored in HttpOnly cookies instead of LocalStorage.
* **Goal**: Find the rationale in under 5 seconds without leaving the terminal.
* **Flow**:
  1. Opens `watcher`, hits `/`.
  2. Types `httponly`.
  3. Fuzzy search instantly displays `ADR-001: Token Storage in HttpOnly Cookies` under topic `auth-system`.
  4. The right side of the modal immediately renders the decision context: *"LocalStorage is vulnerable to XSS attacks; stored access tokens in memory and refresh tokens in HttpOnly cookies."*
  5. User presses `Enter` to jump directly to that section in the preview, or `Esc` to return to their work.

### User Story 4: "Organizing Sprawling Features into Manageable Subtopics"
* **Actor**: Developer working on a sprawling epic (`perf-optimization`).
* **Goal**: Break down the topic into bite-sized subtopics to avoid AI prompt context bloat.
* **Flow**:
  1. User navigates to `perf-optimization` and hits `n`.
  2. Input modal asks: `Create: (1) Sibling Root Topic  (2) Subtopic under 'perf-optimization'`.
  3. User presses `2`, types `query-batching`, tags it with `database, sql`.
  4. `watcher` scaffolds `.watcher/topics/perf-optimization/subtopics/query-batching/topic.md` with standard frontmatter and MADR template.
  5. The tree immediately updates with a nested leaf:
     ```
     ▼ 󰉋 perf-optimization
       └─ 󰉌 query-batching
     ```
  6. The user begins a fresh, focused AI session with zero noise from unrelated tasks.

---

## 6. Implementation Architecture in Go

### 6.1 Component Hierarchy (Bubbletea Elm Architecture)

```mermaid
flowchart TD
    Root[Root App Model (tea.Model)] --> Header[HeaderBar Component]
    Root --> SplitView[SplitView Container]
    Root --> BottomBar[CommandBar & Toast Notification System]
    Root --> ModalOverlay{Modal Overlay Manager}

    SplitView --> TreeView[Topic Tree Component (bubbles/list)]
    SplitView --> Preview[Markdown Viewport (glamour + bubbles/viewport)]
    SplitView --> Timeline[Checkpoint Timeline Component]

    ModalOverlay --> LaunchModal[Agent Launch Modal Component]
    ModalOverlay --> SearchModal[Fuzzy Search Modal Component (textinput)]
    ModalOverlay --> HelpModal[Keyboard Help Modal Component]
    ModalOverlay --> NewTopicModal[New Topic Creation Wizard]
```

### 6.2 Key Go Dependencies & Roles
- **`github.com/charmbracelet/bubbletea`**: Core state machine and event loop.
- **`github.com/charmbracelet/lipgloss`**: Styling, layouts, color palettes, borders, responsive padding.
- **`github.com/charmbracelet/glamour`**: High-aesthetic markdown rendering with Chroma syntax highlighting.
- **`github.com/charmbracelet/bubbles`**: Ready-to-use widgets: `viewport`, `textinput`, `spinner`, `list`, `key`.
- **`github.com/sahilm/fuzzy`**: High-performance in-memory fuzzy search for topics, ADRs, and tags.
- **`github.com/fsnotify/fsnotify`**: Hot-reloading watcher for `.watcher/topics/**/*.md` and `AGENTS.md`.

---

## 7. Glamour Custom Stylesheet (`watcher-dark.json`)

To ensure Glamour matches Lipgloss styles seamlessly, `watcher` bundles a bespoke Glamour style JSON:
- H1: Electric Violet foreground, bold, padded underline `─`.
- H2: Cyan Neon foreground, bold.
- H3: Subtly muted foreground with left block indicator `▎`.
- Code blocks: Dark background `#151921` with rounded terminal box.
- Blockquotes: Slate Violet border with italicized text.
- Checkboxes: `[x]` rendered as green `✔`, `[ ]` rendered as dim gray `○`.
- Tables: Lipgloss rounded border styling with highlighted header row.

---

## 8. Summary & Next Steps for Engineering

This design specification transforms `watcher` from a plain CLI script into a **tier-1 developer tool** with the visual polish and tactile responsiveness demanded by modern engineers.

1. **Phase 1**: Scaffold Go project layout (`cmd/watcher/main.go`, `internal/ui/`, `internal/topic/`).
2. **Phase 2**: Implement Lipgloss theme system with adaptive colors and box styles.
3. **Phase 3**: Implement Split Tree + Glamour Markdown Viewport with responsive resizing.
4. **Phase 4**: Implement Agent Launch Modal with cmux/tmux and foreground handover support.
5. **Phase 5**: Implement Fuzzy Search Modal and Checkpoint Timeline.
