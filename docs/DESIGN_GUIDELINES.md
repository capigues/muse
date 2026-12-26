# Muse — Frontend Design & Style Guidelines ("TDK Deck")

## 1. Visual Direction
Inspired by Japanese cassette hardware (TDK/Maxell) and Teenage Engineering precision: stark obsidian surfaces, hairline borders, sharp corners, high-contrast chrome typography, and a single **signal vermilion** accent reserved for active playback and primary CTAs.

**Hard rule:** No SoundCloud-style vertical waveform bars or soft consumer glassmorphism.

---

## 2. Color Tokens (`:root`)

| Token | Hex | Role |
| :--- | :--- | :--- |
| `--bg` | `#09090B` | Primary page canvas (obsidian) |
| `--surface` | `#121216` | Elevated panels, player bar, active track row |
| `--surface-hover` | `#1A1A20` | Interactive row / card hover |
| `--spine` | `#1F1F26` | Mixtape cover tape-spine strip |
| `--border` | `#27272E` | 1px structural hairlines |
| `--text` | `#F4F4F5` | Primary ink |
| `--text-secondary` | `#D4D4D8` | Chrome labels, catalog IDs, secondary metadata |
| `--text-muted` | `#8E8E99` | Timestamps, genres, subtle captions |
| `--accent` | `#FF3B1F` | Signal vermilion — primary CTA, playing state, rail fill |
| `--accent-hover` | `#E63218` | Primary CTA hover |
| `--accent-ink` | `#FFFFFF` | Text on `--accent` |
| `--status-ready` | `#22C55E` | Track ready / published indicator |
| `--status-warn` | `#F59E0B` | Processing / draft indicator |
| `--status-error` | `#EF4444` | Failed upload / validation error |

---

## 3. Typography

- **UI & Headings:** `Space Grotesk`, `Inter`, `system-ui, sans-serif` (tight tracking `-0.02em` on headings).
- **Data, Catalog & Time:** `IBM Plex Mono`, `JetBrains Mono`, `ui-monospace, monospace` with `font-variant-numeric: tabular-nums`.
  - Always use monospace for: track numbers (`01`), durations (`03:48`), catalog serials (`MUSE // 042`), stream/download counts, and analytics deltas.
- **Scale:**
  - Page title: `24px` (`1.5rem`, bold)
  - Section / Mixtape title: `18px` (`1.125rem`, bold)
  - Body / Track title: `14px` (`0.875rem`, regular/medium)
  - Metadata / Labels: `12px` (`0.75rem`, mono uppercase for catalog tags; never smaller than `12px`).

---

## 4. Layout, Radii & Borders

- **Radii:** Sharp `2px` (`--radius: 2px`) across cards, buttons, inputs, and player bar; `1px` for scrubber playhead. Never use pill buttons (`9999px`) or heavy rounding (`> 4px`).
- **Borders:** `1px solid var(--border)` for structure instead of drop shadows.
- **Grid:** Max content width `1120px`, `24px` desktop gutter (`16px` mobile). Bottom padding `88px` on `<main>` to clear the persistent `64px` player bar.

---

## 5. Signature Components

1. **Mixtape Cover + Tape Spine:**
   - Square artwork paired with a `16px` left vertical spine (`--spine` bg, `--accent` rotated mono catalog/index label).
2. **Tracklist Row:**
   - `1px` hairline dividers, `3px solid transparent` left rail.
   - Currently playing track: `--surface` background, `3px solid var(--accent)` left rail, `--accent` playing indicator (`●`) and title.
3. **Persistent Player Bar (`64px` fixed bottom):**
   - `--surface` bg, `1px solid var(--border)` top border.
   - **Hairline Tape Scrubber:** `2px` track (`--border`), `--accent` progress fill, crisp `8px × 10px` `--text` block playhead.
   - Controls: Prev / Play-Pause / Next, track info, scrubber with tabular `MM:SS` timestamps, volume, and queue toggle.
4. **Creator Dashboard / Analytics:**
   - Dense tabular layout with mono counts (`STREAMS`, `DOWNLOADS`, `LIKES`), range selector (`7D` / `30D` / `ALL`), and optional shadow-model comparison toggle for admins/creators.

---

## 6. Interaction & Accessibility

- Transitions: snappy `120ms ease-out` (respect `prefers-reduced-motion`).
- Focus rings: `2px solid var(--accent)` with `2px` offset on all interactive elements.
- Keyboard shortcuts in player: `Space` (play/pause), `←` / `→` (seek ±5s) when not focused in an input/textarea.
