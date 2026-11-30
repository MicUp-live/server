# UI design-system rework — handoff spec (TEMPORARY)

> **Temporary file.** This spec exists so any agent or provider can pick the
> work up mid-stream. Delete `docs/tasks/UI_REWORK.md` (and the empty
> `docs/tasks/` folder) in the final commit before `refactor/ui-design-system`
> is merged. Durable outcomes belong in `docs/BRANDING_GUIDE.md` / `TASKS.md`.

Branch: `refactor/ui-design-system` (from `main` @ `501e899`).
Frontend: Preact + Vite in `web/`. Read `AGENTS.md` first.

## 1. Goal

Replace the "one stacked-card pattern everywhere" UI with a small shared
component layer and per-surface layouts, so the host queue, Stage TV, singer
phone and landing each fit their job. The palette and app logic stay; this is
a layout/consistency pass, not a rewrite.

## 2. Context — review findings (2026-11-30, all 10 vignettes on local stack, `main`)

App logic is solid: 9/10 vignettes passed; the failure was a stale selector.
What falls short is layout and consistency.

**Codebase**
- No component layer: no shared Button / Badge / Card / Modal / Tabs.
  18 hand-built modals (each with its own backdrop, header, close button).
- 1,162 inline `style={{}}` objects across 73 JSX files. Worst offenders:
  `CreateShowModal.jsx`, `CatalogFavoritesView.jsx`, `EditProfileModal.jsx`,
  `StageSections.jsx`.
- 5,690 CSS lines across 18 files, 24 `!important`.
- 398 emoji used as icons.
- Status names drift across surfaces: CALLED TO STAGE / ON STAGE /
  NOW SINGING / UP NEXT / ON DECK / IN THE HOLE.
- Colors are already fully tokenized (`check-tokens` = 0 violations). Keep it so.

**Host live queue (`/kj/queue/event/:id`, 1440×900)**
- ~800px column (`kj.css` max-width 760–880) of stacked cards; ~45% of the
  screen empty.
- 6–7 equal-weight emoji buttons per card; badge piles.
- Cluttered header toolbar; stats strip occupies prime space.

**Stage TV (`/stage/event/:id`, 1280×720)**
- Disagreed with host/singer after a reorder: wrong UP NEXT; finished singer
  still shown as NOW SINGING. Investigate `useQueuePolling` / stage data
  source; fix if real.
- "No other singers in line yet" shown beside a populated UP NEXT card.
- Click affordances on a TV (Show QR, Fullscreen, CLICK TO ENLARGE).
- Empty bottom quarter; oversized clock.

**Singer mobile (`/e/:code`, 390×844)**
- Write-in CTA causes horizontal page overflow.
- Toasts cover the header and go stale (ON DECK toast while drawer says #3).
- Song titles truncated in favour of chips.
- Queue drawer: dense card-in-card with emoji.
- Unverified-email banner too big and not dismissible.

**Landing (`/`)**
- No desktop layout at 1440.
- Full-width amber "My Favorites" button outweighs the primary action.
- Hero copy changes to the new tagline (see W5).

**Vignettes**
- `scripts/vignettes/vignettes/fair-priority-rotation.mjs` (~line 34–37) matches
  the text `ON DECK (UP NEXT)`; update to the canonical label and prefer
  `data-testid`.

## 3. Constraints / rules

- Branch from local `main`; conventional commits, one per coherent unit;
  never amend, never `--no-verify`, **never push** (the owner pushes).
- Single dark theme, no toggle. Palette: coral `#ff2a5f` / amber via tokens in
  `web/src/styles/tokens.css`. No hard-coded colors outside the allowlist;
  `node web/scripts/check-tokens.js` must pass.
- Fonts: Syne (display), Plus Jakarta Sans (body), JetBrains Mono (labels),
  self-hosted in `web/public/fonts`. Optional: a self-hosted, OFL-licensed
  condensed companion for singer names on TV/host (not added yet — if added,
  record the licence file next to the font).
- Functional UI copy stays plain. Brand voice only in hero/marketing copy.
- Do not name any third-party character/IP as inspiration anywhere in the repo.
- Dark ink (`--color-on-accent`) on coral/amber fills, never white.
- Keep existing behaviour and API contracts; this is presentation work.
  Any behaviour fix (e.g. stale TV state) gets its own `fix(...)` commit + test.
- Don't attempt the full inline-style sweep (see W7, later).

## 4. Design references (principles of the approved mockup)

The mockup was a throwaway artifact; these are its principles:

1. **Per-surface layouts.** Host = dense full-width table with one sticky
   primary action "Next singer". TV = two-column board (big current singer
   left; up next + QR right). Phone = ticket view of *your* request.
2. **One primary action per view.** Everything else is secondary, ghost, or in
   an overflow menu.
3. **No emoji as icons.** Small inline SVG line icons, or none.
4. **Mono uppercase micro-labels** (JetBrains Mono, ~11–12px, letter-spaced)
   for status and metadata.
5. **Status stripes** (4px left border: yellow on stage, cyan on deck) instead of
   badge piles. No genre colors (removed at user request). At most one status badge per row.
6. **Clear type scale.** Display (Syne 800) only for hero/singer names; body
   Plus Jakarta; labels mono.
7. **Fewer nested containers.** Rows and dividers, not cards in cards.

### Canonical status vocabulary (`web/src/components/ui/status.js`)

| Key | Label (all surfaces) | Backend status | Meaning |
| --- | --- | --- | --- |
| `pending` | `PENDING` | `pending` | awaiting host approval (staging) |
| `waiting` | `IN LINE` | `accepted` (2nd+) | accepted, waiting |
| `ondeck` | `ON DECK` | `accepted` (1st in line) | next to be called |
| `onstage` | `ON STAGE` | `up_next` | host called them; performing |
| `done` | `DONE` | `completed` | sung |
| `declined` | `DECLINED` | `rejected` | host declined |
| `cancelled` | `CANCELLED` | `cancelled` | singer withdrew |

Decision (W1): the backend has a single "called" state (`up_next`), so
"called" and "singing" collapse into one label, `ON STAGE`, on every surface.
The Stage TV uses headings from `STAGE_HEADING` (`ON STAGE`, `UP NEXT`,
`WAITING FOR SINGERS`). `splitStage()` only treats `up_next` as on stage —
the first waiting singer is never promoted to "now singing".

Surfaces must import labels from this module instead of hard-coding strings.

### Fill rule (decided 2026-11-30, after walkthrough review; REVISED same day: see checklist — one solid yellow main action per screen, solid red only for End show)
Primary buttons are OUTLINED: 2px `--color-accent` border, `--color-accent-text`
(#ff5c80) label, transparent fill; hover `--color-accent-tint`, active
`--color-accent-tint-strong`. Solid fills are reserved for caution: the
`danger` variant / `.btn-danger` is filled `--color-error` with dark ink
(9.9:1). Selected states (singer view tabs, letter pills, pitch picker) and
"solid" status badges (ON STAGE / ON DECK) use a tint + coloured border +
coloured text, never a fill. Contrast: #ff2a5f text is only 4.28:1 on
surface-elevated, so coral text uses `--color-accent-text` (6.24:1 on
surface, 5.28:1 on elevated, 5.5:1 on the hover tint). Not yet converted
(W7): avatar circles, toggle-switch on state, kiosk announcement ticker,
assistant-import mode tabs, favourite-artist "All" chip, docs/why pages.

## 5. Work units

Tick the checklist (§6) in the same commit that completes a unit.

### W0 — Handoff spec
This file. Commit `docs(tasks): add UI design-system rework handoff spec`.

### W1 — Primitives (`web/src/components/ui/`)
- `Button` (variants primary/secondary/ghost/danger; sizes sm/md/lg; dark ink
  on coral; `icon` prop; renders `<a>` when `href`), `Badge` (one shape,
  tones neutral/accent/chorus/success/error), `Card`, `Sheet` (modal/drawer
  shell with backdrop, title, close, footer, Esc + focus), `Tabs`, `Field`
  (label + input/textarea + hint/error), `ToastRegion` (single stacking region
  below the header, auto-dismiss, replace-by-key so state toasts don't go
  stale), `Icon` (inline SVG line icons, small set), `status.js` vocabulary.
- One CSS file `ui.css` using tokens only. `data-testid` passthrough on all.
- **Accept:** build passes; unit tests for `status.js`; check-tokens passes.

### W2 — Host live queue → table
- Full-width layout (drop the 760–880px cap for the live queue).
- Table columns: pos, singer, song (+artist), key/notes, wait, actions.
- Sticky header with one primary `Next singer`; other header actions secondary
  or in an overflow menu; stats calm (inline, small, not prime space).
- Row actions max 2–3 visible + overflow menu; status stripe on the row (no genre color);
  single status badge from the vocabulary.
- **Accept:** host vignettes still pass (queue-lifecycle, fair-priority,
  show-policies, host-reorder); no emoji in row actions; 1440 screenshot
  uses the full width.

### W3 — Stage TV → two-column board
- Left: big current singer (status from vocabulary) + song. Right: ordered
  next 3 + QR card. No click affordances (Show QR / Fullscreen / click to
  enlarge) visible on the TV; keep keyboard shortcuts if any.
- Fix empty/contradictory states ("No other singers" beside a populated
  UP NEXT). Smaller clock; no empty bottom quarter.
- Investigate stale state after reorder/complete; fix + test if real.
- **Accept:** TV agrees with host order in host-reorder vignette; no
  contradictory copy in any state.

### W4 — Singer mobile
- Queue drawer as a ticket view: position, wait, song, change/leave actions.
- Fix write-in CTA horizontal overflow (no `scrollWidth > innerWidth`).
- Song titles win over chips (chips wrap/shrink, titles 2-line clamp).
- Unverified-email banner compact + dismissible (session).
- Toasts go through `ToastRegion`; state toasts keyed so they replace/clear
  when queue state changes.
- **Accept:** queue-lifecycle & favorites vignettes pass with zero overflow
  findings at 390px.

### W5 — Landing
- Hero: "Clock out. / Queue up." (Syne, two lines).
- Subhead (plain): browse the songbook from your seat, request a song, and
  watch your spot in line.
- Desktop two-column layout at ≥1024px (hero left, entry card right).
- `Open Songbook` is the primary; My Favorites becomes a text link.

### W6 — Vignette selectors
- `fair-priority-rotation.mjs` uses the canonical label / `data-testid`.
- Add `data-testid`s where vignettes depend on text that changed.

### W7 — Later (not in this branch unless time allows)
- Migrate remaining hand-built modals to `Sheet` (18 total).
- Inline-style sweep, worst-first: CreateShowModal, CatalogFavoritesView,
  EditProfileModal, StageSections, then the rest of the 73 files.
- Replace remaining emoji icons with `Icon`.
- Remove dead CSS / `!important` from kj.css, Home.css etc.
- Optional condensed display face for names.

## 6. Progress checklist

- [x] W0 Handoff spec
- [x] W1 Primitives + status vocabulary
- [x] W2 Host live queue table
- [x] W3 Stage TV board
- [x] W4 Singer mobile
- [x] W5 Landing
- [x] W6 Vignette selectors / testids
- [x] Final vignette run + screenshots
- [x] Fill rule: outlined primary buttons, fills only for danger
- [ ] W7 (later) full migration

### Walkthrough fixes (approved 2026-11-30)

- [x] F1 TV "SHOW ENDED" after restart — not a stuck state: server bumps queue_version on restart, TV catches up on next 3.5s poll; vignette now waits for it
- [x] F2 Ended show TV → clean ended screen (no stage singer, QR, or announcement)
- [x] F3 Singer toasts keyed by state (`TOAST_KEYS`): show-status, request-submit, singer-action, queue-state; success only after server confirms
- [x] F4 Mobile toasts at bottom above safe area (≤640px) so headers are never covered
- [x] F5 Singer's own tickets sorted by queue position (`ticketOrder.js`)
- [x] F6 Singer cancel kept as `cancelled` (was hard-deleted) so host History shows it; Go test added; no Restore on cancelled rows
- [x] F7 Singer rotation rows: neutral fill + colored left border/name
- [x] F8 Landing code input full width, shorter placeholder
- [x] F9 Landing headline white; accent only on the final period
- [x] F11 Default toast type success (check icon), on-stage toast `stage` type (mic icon); `countLabel` pluralization; pending ticket shows "Pending"; calm write-in tag + Find track link
- [x] F12 Vignette screenshots wait for finite animations to settle
- [x] Palette switch to mic yellow (tokens only): accent #f5c842, on deck/info → cyan (#4dd8f0, later #2ee6d6; favorites later moved to star gold #ffb86b), warning → orange #fb923c, error → red #ff5a5f, --genre-accent default cyan (later removed). Ratios in docs/BRANDING_GUIDE.md §3.4
- [x] Solid yellow (`.ui-btn--main` / `.btn-main`) for the one main action per screen: Open Songbook, Join show, Request song, Next singer. Red fill (`--destructive`) only for End show. Danger (Decline/Remove/Delete) is a red outline. Replaces the all-outlined primary rule from 8af4f8c for that one action.
- [x] ~~Mic-grille pattern tokens~~ (41904dd), removed in 268de47 at user request: ON STAGE is a plain surface + 6px yellow stripe (`--stripe-onstage`) + label; Decline/Remove/Delete a plain red outline with red text; paused/unavailable a dashed neutral border + the reason in words. No patterns, no plates.
- [x] Solid fills are button-sized only (buttons, small badges, chips, toggles, dots); audit found no card/panel/banner with a yellow or red fill.
- [x] Cyan → #2ee6d6 (chorus, sparkle, info, on deck; chorus-light #7ff0e6). 12.53 bg / 11.78 surface / 10.76 alt / 9.97 elevated.
- [x] Genre-specific coloring removed: no --genre-accent tokens, no song/genre stripes (rows, TV song), genre chips neutral outlined, genre text in neutral text colors. Cyan only for info and on deck.
- [x] Favorites on their own color: `--color-favorite` #ffb86b (+ tint / tint-strong / border). Stars, toggles, ★ Favorites tab, favorite-artist chips, favorites list/page, Home and menu count badges moved off cyan. Cyan is now info + on deck (+ key/pitch tags) only. Warning orange #fb923c is close in hue (27° vs 31°) — flagged, unchanged.
- [x] Favorites recolored star gold → soft violet `#b794f6` (user: gold too close to yellow and warning orange). Tints/border rebased on 183,148,246. 7.54:1 surface, 6.38:1 elevated, ink on fill 7.68:1; hue 87° from cyan, 97° from red. Warning orange unchanged. Note: unused `--color-purple` #c084fc is ΔE 14.6 from it.
- [x] Favorites → mic yellow (`--color-favorite` aliases the accent tokens); violet and the unused `--color-purple*` tokens removed.
- [x] Song screens stop leaning on yellow: `--color-go` (cyan) + `.btn-go` / `.btn-go-outline` (`.ui-btn--go*`). Solid cyan for the main positive action (request Submit, kiosk Send, Save, + Add Song, Import); cyan outline for row Request buttons; catalog tabs, letter bar, search highlight, selected rows and import tabs in cyan. Host Next singer and landing Open Songbook stay solid yellow (not song-oriented).
- [x] Kiosk announcement ticker no longer a solid yellow banner (button-sized fill rule).
- [x] Live status green `--color-live` #5aeb5a (mixer LED): singer Live Queue button with static `.live-led`, drawer live status, songbook live dot, host Live badge. Paused → warning orange. Success later unified onto it (`--color-success*` alias `--color-live*`; old #34d399 was ΔE 24 from cyan).
- [x] Neutral hover for secondary buttons (`.btn-secondary`, profile quick-edit/role toggle, guest avatar, QR close): lighter border + surface, no yellow.
- [x] Host Paused badge uses new `.ui-badge--warning` (orange), matching the singer side.
- [x] Login: passkey button drops the indigo (Discord) fill and is the screen's solid-yellow main action; password submit is secondary (solid yellow only when passkeys are unsupported).
- [x] Singer header: removed the status dot next to the song count (the Live Queue LED already carries show state); dropped the now-unused dotColor/dotGlow from showStatus. The songbook card's "Live in" pill dot is a status pill, not a count, and stays.
- [ ] Delete this file before merge

## 7. Verification

From repo root (`/home/bcedar/Documents/micup.live/server`):

```bash
npm --prefix web run build          # production build
npm --prefix web test               # node --test unit tests
node web/scripts/check-tokens.js    # token / hard-coded color gate
git diff --check
```

Vignettes (local stack; Postgres + LocalStack containers must be up):

```bash
mise run dev            # backend on :3000 (terminal 1)
mise run web:dev        # Vite on :3000, proxies /api to :8080 (terminal 2)
npm --prefix scripts/vignettes run run -- --vignette <name> --base-url http://localhost:3000
```

Vignette names: queue-lifecycle, fair-priority-rotation, show-policies,
host-reorder-and-reconnection, round-robin-and-admission, kiosk-patron-session,
favorites-and-edge-cases, songbook-catalog-management,
songbook-import-management, account-privacy.

If the local DB was reset, the saved bot accounts are gone. Bootstrap fresh
ones into a throwaway auth dir and point the runner at it:

```bash
export MICUP_AUTH_DIR=/tmp/micup-vig-auth
node scripts/vignettes/run.mjs --base-url http://localhost:3000 --bootstrap-bots
node scripts/vignettes/run.mjs --base-url http://localhost:3000 --vignette queue-lifecycle
```

Outputs: `scripts/vignettes/output/<timestamp>-<vignette>/` (gitignored):
`storyboard.html`, `findings.json`, `shots/*.png`.

## 8. How to resume

1. `git switch refactor/ui-design-system && git status --short && git log --oneline main..`
2. Read §6; the first unchecked unit is next. Each completed unit is one
   commit whose message names the unit (e.g. `feat(ui): ... (W1)`).
3. Read the "Notes / decisions" log below for anything in flight.
4. Run §7 checks before and after your unit. Tick §6 in the same commit.

## 9. Notes / decisions log

- 2026-11-30: spec written; branch created from `main` @ `501e899`.
- W1: primitives live in `web/src/components/ui/` (Button, Badge/StatusBadge,
  Card/MicroLabel, Sheet, Tabs, Field, Icon, ToastRegion, status.js, ui.css,
  `index.js` barrel). Old `Toast.css` removed; `Toast` now renders
  `ToastRegion`. `showToast(msg, type, { key, duration })` — keyed toasts
  replace each other; `dismissToast(key)`. New tokens: `--header-height`,
  `--stripe-width`, `--letter-micro`. Legacy `.btn*` classes in global.css are
  untouched (W7 migrates callers).
- W2: host live queue is a grid "table" (`RequestList` → `QueueContent`,
  rows = `RequestCard`, still classed `kj-request-card` for vignettes, plus
  `data-testid="host-queue-row"` / `data-status`). Columns: # (reorder),
  singer, song, key/notes, wait, status, actions. Row actions: staging =
  Accept + Decline; active = Call to Stage + Defer (or Done + Defer when on
  stage; Return to waiting is in the overflow menu); history = Restore; everything else in the row overflow menu.
  Header: sticky, join chip, Pause/Resume, Shout Out, Stage TV, Settings,
  overflow (kiosk, singer view, copy link, chime), primary `Next singer`
  (completes everyone on stage, then calls the first waiting singer;
  `data-testid="host-next-singer"`). Stats moved inline beside the tabs.
  Tabs are `role="tab"` now (vignettes use `getByRole('tab')`). Old
  kj.css header/card/stat rules replaced. Below 1024px rows stack.
- Dev servers: `mise run dev` serves the API on :8080; `mise run web:dev`
  serves Vite on :3000 (not 5173). Use `--base-url http://localhost:3000`.
- W3: Stage TV rebuilt (`Stage.jsx`, `StageSections.jsx`, new `Stage.css`;
  inline `StageStyles` removed). Left panel: ON STAGE + singer + song (neutral, no
  genre stripe), or NEXT SINGER COMING UP (first in line, muted) when nobody is
  called, or WAITING FOR SINGERS + "Scan the code to sing" when empty.
  Right: next 3 in order (+N more) and a compact non-interactive QR card.
  Show QR / Fullscreen / click-to-enlarge removed; keyboard F (fullscreen)
  and Q (big QR) remain for setup. Test hooks: `stage-current-singer`,
  `stage-first-in-line`, `stage-next-name`, `stage-queue-chip`.
- Stale/contradictory TV state — root cause (code reading + vignettes):
  `selectStageSingers()` fell back to `queue[0]` when no request was
  `up_next`, so after the host marked a singer done (before calling the
  next one) the first *waiting* singer was shown as NOW SINGING, and the
  "UP NEXT" card/rotation list were shifted by one relative to host and
  singer views. Also the TV polled every 5s vs 3.5s on the host. Fixed via
  `splitStage()` (only `up_next` is on stage) and a 3.5s TV poll. Backend
  queue_version bumps on every mutation were checked and are fine (no
  server-side staleness found). Verified: host-reorder vignette now asserts
  the TV board order after a reorder (`assertStageBoard`), passes.
- W2 follow-up (fix commit): the on-stage row lost its Defer button in W2;
  show-policies defers an absent singer *after* calling them, so Defer is
  back on on-stage rows and Return moved into the overflow menu.
- W4: singer drawer is a ticket view (`SingerActiveRequests` →
  `singer-ticket`, `data-status`): status badge from `statusFor`, big
  `#N in line` spot (or "Now"), wait text, song/artist/key, Swap song +
  Cancel (`title="Cancel request"` kept). Header calmer: no emoji, bell icon
  toggle, no "You're Up Next" banner (the ticket and the header button say
  ON STAGE). Rotation is a flat ordered list with one ON STAGE / ON DECK
  badge. Declined notices compact. Screen name row "Singing as X · Change
  name" (`#btn-change-screen-name-queue` kept). New
  `components/singerQueue/singerQueue.css`.
- W4: header queue button label from `resolveActiveQueueStatus`:
  "ON STAGE · Head up" / "On deck · #N in line" / "You: #N in line";
  `data-testid="singer-queue-button"`. On deck = first non-up_next item
  (was index 1). Toasts keyed (`singer-queue-state`) and dismissed when the
  state no longer applies — root cause of the stale "you're on deck" toast.
- W4: verify-email banner is compact and dismissible per session
  (`micup:verify-banner-dismissed`). Write-in CTA wraps (`ui-btn--wrap`,
  `data-testid="singer-write-in-cta"`). Catalog titles clamp at 2 lines;
  chips are xs and truncate. Emoji dropped from Request/Send Request,
  Songs/By Artist tabs and resume toasts.
- W5: landing hero "Clock out. / Queue up." (Syne, each line nowrap,
  second line coral) with a mono kicker and plain subhead. ≥1024px is two
  columns (hero left, entry card right). Entry card: "Singing tonight?",
  code input, primary Open Songbook; My Favorites / Manage Songbooks are
  text links inside the card. No horizontal overflow at 390 or 1440.
- W6: vignettes use test hooks instead of changed copy: `host-pause` /
  `host-resume` (emoji-free Pause regex fallback), `singer-queue-button`
  (fallback filter accepts ON STAGE / On deck), `role="tab"` for host tabs,
  `assertStageBoard()` (stage-current-singer / stage-first-in-line /
  stage-next-name) in fair-priority-rotation and host-reorder; show-policies
  waits for "Head to the stage" instead of CALLED TO STAGE.
- Final verification (2026-11-30): web tests 205/205, build OK,
  check:tokens OK. Vignettes on the local stack (:3000 / :8080): 9/10 pass
  with 0 findings — queue-lifecycle, favorites-and-edge-cases,
  fair-priority-rotation, kiosk-patron-session, round-robin-and-admission
  (4 info), show-policies, host-reorder-and-reconnection,
  songbook-catalog-management, account-privacy. Running them back to back
  trips the API rate limiter (429); space runs ~60s apart.
  songbook-import-management fails: the import job stays at "0 / 3 songs"
  because the SQS import-worker is not running in the `mise run dev` stack
  (no frontend import code changed on this branch). Re-check with the
  worker running before merge.
- Remaining: W7 (Sheet migration of 18 modals, inline-style sweep, dead
  CSS / !important cleanup, emoji elsewhere: host menu, kiosk, docs,
  profile/screen-name modals). Delete this file before merge.
- Fill rule applied (commit `fix(ui): outlined primary buttons; reserve
  fills for danger`): Button primitive, global `.btn-primary` /
  `.btn-success` (outlined), `.btn-danger` / `ui-btn--danger` (filled),
  solid badges → tints, singer view tabs, letter pills, pitch picker.
