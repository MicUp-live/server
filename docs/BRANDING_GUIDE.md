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
* **Subject**: Tilted yellow stage microphone with grey wire-mesh grille, curved yellow cord, coral anger vein (upper-right), cyan four-point sparkles (upper-left), and orange eighth note + excitement lines (lower-left/right), framed on a warm black rounded tile (`#14110f`).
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

### 3.2 Brand & Genre Accents

| Token | Value | Role & Rules |
| :--- | :--- | :--- |
| `--color-accent` | `#ff2a5f` | Primary Electric Coral fill (primary buttons, live stage frame, active focus border) |
| `--color-accent-hover` | `#ff4775` | Primary coral hover fill (`5.74:1` with `--color-on-accent`) |
| `--color-on-accent` | `var(--color-ink-dark)` (`#14110f`) | **Required text color on solid coral, amber, and status fills.** White text (`#ffffff`) on `#ff2a5f` is only `3.65:1` and is prohibited. |
| `--color-chorus` | `#f59e0b` | Secondary Amber Gold highlight (favorites, stage metadata, pitch tags) |
| `--color-chorus-light` | `#fbbf24` | High-luminance amber for small icons & labels on dark surfaces |
| `--genre-accent` | `var(--color-chorus)` | Overridable per-genre slot (`--genre-accent`, `--genre-accent-tint`, `--genre-accent-border`) for tags, queue row left stripes, and Stage TV cards. **Never use `--genre-accent` on buttons.** |

### 3.3 Distinct Error & Status Tokens
Brand coral (`#ff2a5f`) must never double as error state feedback (previously `1.03:1` separation with `#ff3366`).

* `--color-error`: **`#fda4af`** (Desaturated rose; `1.93:1` distinct from coral, crisp on dark surfaces)
* `--color-error-tint`: `rgba(253, 164, 175, 0.14)`
* `--color-error-border`: `rgba(253, 164, 175, 0.52)`
* **Accessibility rule**: Error banners (`Banner.jsx`) and validation alerts must always include an explicit icon or text label (plus `role="alert"` where appropriate) — never rely on color alone.
* **Additional status tokens**: `--color-success` (`#34d399`), `--color-warning` (`#fbbf24`), `--color-info` (`#38bdf8`), `--color-purple` (`#c084fc`), all paired with `--color-on-accent` when used as solid fills.

### 3.4 Verified WCAG AA Contrast Ratios

| Pair | Contrast Ratio | Requirement |
| :--- | :--- | :--- |
| `--color-on-accent` (`#14110f`) on `--color-accent` (`#ff2a5f`) | **5.15:1** | Passes WCAG AA normal text (`>= 4.5:1`) |
| `--color-on-accent` (`#14110f`) on `--color-accent-hover` (`#ff4775`) | **5.74:1** | Passes WCAG AA normal text (`>= 4.5:1`) |
| `--color-on-accent` (`#14110f`) on `--color-chorus` (`#f59e0b`) | **8.76:1** | Passes WCAG AAA (`>= 7.0:1`) |
| `--color-error` (`#fda4af`) on `--color-bg` (`#0b0b10`) | **10.38:1** | Passes WCAG AAA (`>= 7.0:1`) |
| `--color-error` (`#fda4af`) on `--color-surface` (`#13131c`) | **9.76:1** | Passes WCAG AAA (`>= 7.0:1`) |
| `--color-error` (`#fda4af`) on `--color-surface-alt` (`#1c1c28`) | **8.91:1** | Passes WCAG AAA (`>= 7.0:1`) |
| `--color-text` (`#f8fafc`) on `--color-bg` (`#0b0b10`) | **18.77:1** | Passes WCAG AAA (`>= 7.0:1`) |
| `--color-text` (`#f8fafc`) on `--color-surface` (`#13131c`) | **17.64:1** | Passes WCAG AAA (`>= 7.0:1`) |
| `--color-text-muted` (`#a6b4c9`) on `--color-surface` (`#13131c`) | **8.78:1** | Passes WCAG AAA (`>= 7.0:1`) |
| `--color-text-muted` (`#a6b4c9`) on `--color-surface-alt` (`#1c1c28`) | **8.02:1** | Passes WCAG AAA (`>= 7.0:1`) |
| `--color-text-dim` (`#8b9bb5`) on `--color-surface` (`#13131c`) | **6.55:1** | Passes WCAG AA (`>= 4.5:1`) |
| `--color-text-dim` (`#8b9bb5`) on `--color-surface-alt` (`#1c1c28`) | **5.98:1** | Passes WCAG AA (`>= 4.5:1`) |

---

## 4. Typography

Self-hosted fonts live in `web/public/fonts`:
1. **`Syne` (`--font-display`)** — Geometric display face (`700`, `800`) for the landing hero headline, page headers, and Stage TV `NOW SINGING` / song callouts. Use crisp single-color fills (`--color-text-bright` or `--genre-accent`); do **not** apply multi-stop gradient text clipping.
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
  * `--shadow-sticker-genre`: `4px 4px 0 0 var(--genre-accent)` (TV `Up Next` card, stage QR card)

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
| **Stage TV (`/stage/event/:id`)** | Solid `--color-bg` backdrop, large `Syne` 800 `"NOW SINGING"` & `"UP NEXT"` display typography, flat sticker shadows (`--shadow-sticker-accent` / `--shadow-sticker-genre`), and `--genre-accent` song-title/left-stripe slot (never on buttons). |
