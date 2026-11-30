# MicUp.live — Brand Identity & Design System Guide
*Version 2.0 • Dark Sticker Energy & Single-Theme Accessibility*

---

## 1. Brand Essence & Narrative

### 1.1 Personality & Visual Direction
**MicUp.live** pairs utilitarian dive-bar clarity with playful sticker-book catharsis: bold dark ink outlines, crisp `2px` solid borders, flat offset shadows, and expressive anime emotion symbols (`sparkles`, `anger vein`, `excitement lines`, `music notes`) used purely as visual accents.

The interface ships in a **single dark theme** (`web/src/styles/tokens.css`, no light/dark toggle) designed for dim karaoke rooms and bar lighting without glare or blurry neon haze.

### 1.2 Copy Guardrails
* **Functional UI stays plain**: Controls, statuses, and stage indicators use crisp, unmistakable labels — **`Queue Open`**, **`Request Song`**, **`Up Next`**, **`Now Singing`**, **`Show QR`**, **`Open Songbook`**. Never hide functional state behind jokes or cryptic slogans.
* **Marketing & landing surfaces carry the wit**: Playful karaoke-catharsis taglines (for example, *"Scream it out. Skip the binder."*) live only in marketing headings such as the home hero (`Home.jsx`) or promotional pages (`WhyMicUp.jsx`).
* **Pro-audio clarity**: Retain accurate karaoke terms where singers and hosts expect them (`-1♭` / `+2♯` semitone transposition, manufacturer disc codes, join codes).

---

## 2. Vector Brandmark, Favicon & App Icons

### 2.1 Canonical Brandmark (`web/src/components/BrandIcon.jsx`)
* **Subject**: Tilted yellow stage microphone with grey wire-mesh grille, curved yellow cord, red anger vein (upper-right), cyan four-point sparkles (upper-left), and orange eighth note + excitement lines (lower-left/right), framed on a warm black rounded tile (`#14110f`).
* **Vector Hygiene**: Rendered as crisp SVG geometry with dark `#0b0b10` sticker strokes and rounded caps. Do not wrap the mark in blurred `drop-shadow` glows.
* **Tile Prop**: `showTile` defaults to `true` for standalone placements (landing hero, 404 page, Kiosk/Stage headers) and can be disabled when embedded inside another container.

### 2.2 Simplified `16×16` Favicon (`web/public/favicon.svg`)
* Preserves silhouette legibility at `16×16` pixels by rendering **only the warm black tile, tilted yellow microphone, and coral anger vein** (`#ff3b5c`). Sparkles, music note, cord tail, and excitement lines are omitted at favicon scale.

### 2.3 PNG App Icons (`web/public/` & `web/index.html`)
Rendered cleanly from the canonical vector mark at:
* `web/public/apple-touch-icon.png` — `180×180`
* `web/public/icon-192.png` — `192×192`
* `web/public/icon-512.png` — `512×512`
* *(Note: The app does not ship a Web App Manifest, so no maskable PNG icon is required.)*

---

## 3. Color System & Contrast Rules (`tokens.css`)

Source of truth: [`web/src/styles/tokens.css`](../web/src/styles/tokens.css). Hardcoded hex/rgb/rgba/hsl color values outside `tokens.css` (except explicitly allowlisted vector artwork in `BrandIcon.jsx`, `EmotionSymbols.jsx`, `.svg` assets, and QR export hex strings) are blocked by `node web/scripts/check-tokens.js`.

### 3.1 Core Surfaces & Borders

| Token | Value | Role |
| :--- | :--- | :--- |
| `--color-bg` | `#0b0b10` | Main application & TV stage background (`0dp`) |
| `--color-surface` | `#13131c` | Cards, headers, modals, stage panels (`1dp`) |
| `--color-surface-alt` | `#1c1c28` | Inputs, secondary queue rows, recessed containers (`2dp`) |
| `--color-surface-elevated` | `#222233` | Elevated popovers & nested menus (`3dp`) |
| `--border-width` | `2px` | Canonical solid sticker border width |
| `--color-border` | `#28283c` | Default solid card/control border |
| `--color-border-strong` | `#3b3b54` | Emphasized card/sticker border & hover frames |
| `--color-ink-dark` | `#14110f` | Warm black sticker outline & dark-on-bright button/badge ink |

### 3.2 Brand Accents

| Token | Value | Role & Rules |
| :--- | :--- | :--- |
| `--color-accent` | `#f5c842` | **Mic Yellow** (softened from the icon's `#ffd633`). Small elements only: outline buttons and their text, the active tab, the ON STAGE stripe and badge, focus rings, the `.live` wordmark accent, and the one solid main-action fill per screen. Never a large surface. |
| `--color-accent-text` | `#f5c842` | Yellow text/icons on dark. Passes AA everywhere (see 3.4), so no separate darker shade is needed. |
| `--color-accent-hover` | `#f7d460` | Hover border/fill for yellow controls (`13.02:1` with ink) |
| `--color-on-accent` | `var(--color-ink-dark)` (`#14110f`) | **Required text color on any yellow or red fill.** |
| `--color-chorus` | `#2ee6d6` | **Icon Cyan**: ON DECK, pitch/key tags, info notices, sparkles (`--color-info` and `--color-sparkle` alias it), and **positive actions on song screens** via `--color-go`. Not for favorites or live status. |
| `--color-go` | `var(--color-chorus)` | **Positive action on song screens** (catalog/search, request sheet, song manager, import, favorites): `.btn-go` / `.ui-btn--go` solid cyan with ink text for the main Submit / Request song / Save / Add; `.btn-go-outline` / `.ui-btn--go-outline` for per-row Request and secondary positives. Also the selection accent there (view tabs, letter bar, search highlight, selected row). Hover `--color-go-hover` (`#7ff0e6`), tints `--color-go-tint` / `--color-go-tint-strong`, border `--color-go-border`. |
| `--color-live` | `#5aeb5a` | **Mixer channel-LED green**: the singer Live Queue button (outline + glowing `.live-led` dot), the queue-drawer "Live stage rotation" status, the songbook live dot and the host Live badge (`.ui-badge--live`). Paused uses warning orange. Glow is a static `--color-live-glow` box-shadow, never animated. `--color-success` and its tint/border alias these tokens, so success and live are one green (the old `#34d399` sat only ΔE 24 from cyan). |
| `--color-favorite` | `var(--color-accent)` (`#f5c842`) | **Mic yellow for favorites**: star/heart icons, favorite toggles, the ★ Favorites tab, favorite-artist chips, the favorites list and count badges. Tints alias the accent tints. On song screens yellow is mostly favorite stars; positive actions there are cyan. (History: cyan → star gold `#ffb86b` → violet `#b794f6` → yellow.) |
| `--color-chorus-light` | `#7ff0e6` | Lighter cyan for small labels on dark |
| _(no genre colors)_ | — | **There is no genre-specific coloring.** Genre and song text use the neutral text colors (`--color-text`, `--color-text-muted`, `--color-text-dim`); genre chips are neutral outlined (`--color-border`, muted text). Cyan is only for info and ON DECK. |

### 3.3 Distinct Error & Status Tokens
Yellow means "go", red means "careful". Amber is retired: ON DECK moved to cyan and warnings/paused moved to orange so nothing competes with the yellow.

* `--color-error`: **`#ff5a5f`** (the icon's red) for error text, danger outlines and the single solid red fill (End show confirm).
* `--color-error-tint`: `rgba(255, 90, 95, 0.14)`; `--color-error-border`: `rgba(255, 90, 95, 0.55)`
* `--color-warning`: **`#fb923c`** (orange, paused/warnings; host and singer Paused badges use `.ui-badge--warning`), `--color-success`: `var(--color-live)` (`#5aeb5a`, unified with live green), `--color-info`: cyan, `--color-live`: `#5aeb5a` (live status).
* **Accessibility rule**: every state also carries a word or icon (and a stripe where relevant). Yellow and cyan have almost the same lightness (`1.01:1`), so they are never the only difference between two states.

### 3.3.1 Fill rule
A fill marks the **one big move** on a screen, and its color says go or careful. **Solid fills are button-sized only**: buttons, small badges, chips, toggles and dots. Cards, rows, panels and banners are never filled yellow or red (at most a soft tint).
* **Solid yellow** (`.ui-btn--main`, ink text): the single main action per screen — Open Songbook (landing), Join show (join dialog), Next singer (host), Sign In / Create Account with Passkey (login; the password submit takes the fill only when passkeys are unsupported). End show is a native confirm, so the red fill sits on the Danger-zone End Show button that opens it.
* **Solid cyan** (`.ui-btn--go` / `.btn-go`, ink text): the positive main action on a **song screen** — Request song / Submit (request sheet, kiosk), Save (edit song, edit request, replace song), + Add Song (song manager, favorites), Import. Per-row Request buttons are cyan-outlined. Yellow on song screens is mostly favorite stars.
* **Solid red** (`.ui-btn--destructive`, ink text): only the End show confirm.
* **Hover on neutral controls is neutral**: secondary/ghost buttons and small icon buttons get `--color-border-strong` and a lighter surface (`--color-surface-elevated` / `--color-surface-hover`) on hover, never yellow.
* Everything else is outlined: `.ui-btn--primary` (yellow outline + yellow text), secondary/ghost neutral, and `.ui-btn--danger` (plain red outline + red text) for Decline / Remove / Delete.

### 3.3.2 State marks (no patterns)
* **ON STAGE** (host row, singer rotation row, TV now-singing card): plain neutral surface, a 6px yellow left stripe (`--stripe-onstage`) and the ON STAGE label. No hatch, tint or solid fill.
* **ON DECK**: cyan stripe (`--stripe-width`, 4px) and the ON DECK label.
* **Paused / unavailable**: dashed neutral border (`.is-unavailable`) and the reason in words ("Paused by the host", "Show ended").
* No background patterns anywhere in the UI.

### 3.4 Verified WCAG Contrast Ratios

| Pair | Ratio | Result |
| :--- | :--- | :--- |
| Yellow `#f5c842` on `--color-bg` `#0b0b10` | **12.36:1** | AAA |
| Yellow on `--color-surface` `#13131c` | **11.62:1** | AAA |
| Yellow on `--color-surface-alt` `#1c1c28` | **10.61:1** | AAA |
| Yellow on `--color-surface-elevated` `#222233` | **9.83:1** | AAA |
| Yellow on its 12% tint over surface | **9.09:1** | AAA |
| Ink `#14110f` on yellow fill | **11.84:1** | AAA |
| Ink on yellow hover `#f7d460` | **13.02:1** | AAA |
| Cyan `#2ee6d6` on bg / surface / surface-alt / elevated | **12.53 / 11.78 / 10.76 / 9.97:1** | AAA |
| Cyan on its 12% tint over surface | **9.31:1** | AAA |
| Cyan light `#7ff0e6` on surface / surface-alt | **13.63 / 12.45:1** | AAA |
| Ink `#14110f` on cyan fill / cyan hover `#7ff0e6` | **12.00 / 13.89:1** | AAA |
| Live green `#5aeb5a` on bg / surface / surface-alt / elevated | **12.59 / 11.84 / 10.81 / 10.01:1** | AAA |
| Live green on its 12% tint over surface | **9.29:1** | AAA |
| Live / success `#5aeb5a` vs cyan / yellow | hue **55° / 75°**, ΔE **65 / 70** | Distinct by hue; lightness is ~1.0:1, so live/success always carry the LED dot, ✓ icon or a word |
| Red `#ff5a5f` on bg / surface / surface-alt / elevated | **6.43 / 6.05 / 5.52 / 5.12:1** | AA |
| Ink on red fill | **6.16:1** | AA |
| Orange `#fb923c` on surface / surface-alt | **8.16 / 7.45:1** | AAA |
| `--color-text` `#f8fafc` on `--color-surface` | **17.64:1** | AAA |
| `--color-text-muted` `#a6b4c9` on `--color-surface-alt` | **8.02:1** | AAA |
| `--color-text-dim` `#8b9bb5` on `--color-surface-alt` | **5.98:1** | AA |

---

## 4. Typography

Self-hosted fonts live in `web/public/fonts`:
1. **`Syne` (`--font-display`)** — Geometric display face (`700`, `800`) for the landing hero headline, page headers, and Stage TV `NOW SINGING` / song callouts. Use crisp single-color fills (`--color-text-bright`); do **not** apply multi-stop gradient text clipping.
2. **`Plus Jakarta Sans` (`--font-sans`)** — High x-height UI & catalog sans (`400`–`700`) for search results, modal controls, forms, and buttons.
3. **`JetBrains Mono` (`--font-mono`)** — Tabular monospace (`500`–`600`) for join codes, semitone pitch shifts (`-1♭`, `+2♯`), timers, rotation counts, and API keys.

---

## 5. Sticker Geometry: Radius, Borders & Flat Shadows

### 5.1 Corner Radius Rules
* **Cards, panels, inputs, and buttons (`--radius-card`, `--radius-btn`)**: **`6px`**.
* **No full-pill buttons**: `.btn` and navigation CTA buttons always use `--radius-btn` (`6px`).
* **Chips, tags, status pills, and dots (`--radius-full`)**: Small non-button tags/badges and queue status chips may remain rounded (`9999px`).

### 5.2 Borders & Flat Offset Shadows (Zero Glows)
* **No blurred colored shadows or ambient radial glows**: Never use `filter: blur(...)` halos or `0 0 25px rgba(...)` neon box-shadows.
* **Solid 2px borders**: Cards, inputs, modals, and primary/secondary buttons use `var(--border-width)` (`2px`) solid borders (`--color-border`, `--color-border-strong`, or `--color-ink-dark` on bright accent fills).
* **Flat offset shadows**:
  * `--shadow-sticker-sm`: `2px 2px 0 0 #050508` (buttons, small badges)
  * `--shadow-sticker`: `4px 4px 0 0 #050508` (cards, forms, hero icon frame)
  * `--shadow-sticker-accent`: `4px 4px 0 0 var(--color-accent)` (`Now Singing` TV card, active stage banner, focused hero card)

---

## 6. Emotion Symbol Usage (`web/src/components/EmotionSymbols.jsx`)

* **Components**: `SparkleSymbol`, `AngerVeinSymbol`, `ExcitementLinesSymbol`, `MusicNoteSymbol`.
* **Decorative only**: Every emotion symbol renders with `aria-hidden="true"` and `pointer-events: none` (when floating around marks). Never convey status, queue state, or validation meaning solely via an emotion symbol.
* **Placement restraint**: Use sparingly around focal marks — e.g., framing the hero `<BrandIcon size={112} />` on landing and accentuating the Stage TV `NOW SINGING` panel — without obstructing interactive targets or dense data tables.

---

## 7. Multi-Surface Summary

| Surface | Key Rules |
| :--- | :--- |
| **Landing Hero (`/`)** | Single dark theme, large `BrandIcon` framed with `EmotionSymbols`, single-color `Syne` marketing headline (no pill badge above headline, no blurred backdrop glow), `6px` / `2px` sticker input card, plain `"Open Songbook"` action button. |
| **Singer Songbook & Queue (`/e/:code`, `/book/:id`)** | `48px` touch targets (`--touch-target-min`), `6px` cards/buttons, `>= 4.5:1` dim/muted metadata, `--color-on-accent` text on accent CTAs, `--color-error` banners with explicit icons. |
| **Host Command Center (`/kj/...`)** | Operational tables and queue cards with `2px` borders, `JetBrains Mono` counters, accessible error/warning states, no glow halos. |
| **Stage TV (`/stage/event/:id`)** | Solid `--color-bg` backdrop, large `Syne` 800 `"NOW SINGING"` & `"UP NEXT"` display typography, flat sticker shadows (`--shadow-sticker-accent`), song title in `--color-text-bright` with no genre stripe; the first UP NEXT row has the cyan ON DECK stripe. |
