export function getWalkthroughCss() {
  return `/* MicUp.live Help Center & Workflow Walkthrough Styles (Stage Obsidian) */
:root {
  color-scheme: dark;
  --bg: #0b0b10;
  --surface: #13131c;
  --surface-alt: #1c1c28;
  --border: #28283c;
  --border-strong: #3b3b54;
  --text: #f8fafc;
  --text-muted: #a6b4c9;
  --text-dim: #8b9bb5;
  --accent: #f5c842;
  --accent-tint: rgba(245, 200, 66, 0.12);
  --accent-border: rgba(245, 200, 66, 0.45);
  --chorus: #2ee6d6;
  --chorus-tint: rgba(46, 230, 214, 0.12);
  --chorus-border: rgba(46, 230, 214, 0.45);
  --live: #5aeb5a;
  --live-tint: rgba(90, 235, 90, 0.12);
  --live-border: rgba(90, 235, 90, 0.45);
  --warning: #fb923c;
  --warning-tint: rgba(251, 146, 60, 0.14);
  --error: #ff5a5f;
  --error-tint: rgba(255, 90, 95, 0.14);
  --error-border: rgba(255, 90, 95, 0.55);
  --discord: #818cf8;
  --discord-tint: rgba(88, 101, 242, 0.14);
  --discord-border: rgba(88, 101, 242, 0.4);
  --ink-dark: #14110f;
  --shadow-sticker: 4px 4px 0 0 #28283c;
  --radius: 6px;
}

* { box-sizing: border-box; }

body {
  margin: 0;
  background: var(--bg);
  color: var(--text);
  font-family: 'Plus Jakarta Sans', system-ui, -apple-system, BlinkMacSystemFont, sans-serif;
  line-height: 1.6;
}

a { color: var(--chorus); text-decoration: none; }
a:hover { text-decoration: underline; }
code {
  font-family: 'JetBrains Mono', ui-monospace, monospace;
  font-size: 0.88em;
  background: var(--surface-alt);
  padding: 1px 5px;
  border-radius: 4px;
  color: var(--chorus);
}

.topbar {
  position: sticky;
  top: 0;
  z-index: 30;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
  padding: 14px 24px;
  background: rgba(19, 19, 28, 0.95);
  backdrop-filter: blur(10px);
  border-bottom: 2px solid var(--border);
}

.topbar-brand {
  display: flex;
  align-items: center;
  gap: 10px;
  font-weight: 700;
  font-size: 1.05rem;
  color: var(--text);
}

.topbar-brand:hover { text-decoration: none; color: var(--accent); }

.badge {
  display: inline-flex;
  align-items: center;
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 0.72rem;
  font-weight: 700;
  letter-spacing: 0.05em;
  text-transform: uppercase;
  background: var(--accent-tint);
  color: var(--accent);
  border: 1px solid var(--accent-border);
}

.badge-cyan {
  background: var(--chorus-tint);
  color: var(--chorus);
  border-color: var(--chorus-border);
}

.topbar-nav {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  font-size: 0.88rem;
  font-weight: 600;
}

.nav-btn,
.btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 7px 13px;
  border-radius: var(--radius);
  border: 2px solid var(--border);
  background: var(--surface-alt);
  color: var(--text);
  font-size: 0.84rem;
  font-weight: 600;
  text-decoration: none;
  cursor: pointer;
}

.nav-btn:hover,
.btn:hover {
  border-color: var(--accent);
  color: var(--accent);
  text-decoration: none;
}

.btn-primary {
  background: var(--accent);
  border-color: var(--ink-dark);
  color: var(--ink-dark);
}

.btn-primary:hover {
  background: #f7d460;
  color: var(--ink-dark);
}

.btn-secondary {
  background: var(--surface-alt);
  color: var(--text);
}

.btn-sm { padding: 5px 10px; font-size: 0.8rem; }

/* Unified Multi-Page Help Shell */
.help-layout {
  display: flex;
  align-items: flex-start;
  max-width: 1440px;
  margin: 0 auto;
}

.help-sidebar {
  width: 276px;
  flex-shrink: 0;
  position: sticky;
  top: 64px;
  max-height: calc(100vh - 64px);
  overflow-y: auto;
  padding: 20px 16px 32px;
  border-right: 2px solid var(--border);
  background: var(--surface);
}

.help-mobile-nav {
  display: none;
  margin-bottom: 18px;
  background: var(--surface);
  border: 2px solid var(--border);
  border-radius: var(--radius);
  padding: 10px 14px;
}

.help-mobile-nav summary {
  cursor: pointer;
  font-weight: 700;
  color: var(--accent);
  font-size: 0.9rem;
}

.help-mobile-nav[open] summary {
  margin-bottom: 12px;
  padding-bottom: 8px;
  border-bottom: 1px solid var(--border);
}

.sidebar-search {
  width: 100%;
  padding: 8px 11px;
  margin-bottom: 14px;
  background: var(--surface-alt);
  border: 1px solid var(--border-strong);
  border-radius: var(--radius);
  color: var(--text);
  font-size: 0.86rem;
}

.sidebar-search:focus {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}

.sidebar-group { margin-bottom: 16px; }
.sidebar-heading {
  font-size: 0.72rem;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.08em;
  color: var(--text-dim);
  padding: 4px 8px;
  margin-bottom: 4px;
}

.sidebar-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.sidebar-link {
  display: block;
  padding: 6px 10px;
  border-radius: var(--radius);
  font-size: 0.85rem;
  font-weight: 500;
  color: var(--text-muted);
  border-left: 3px solid transparent;
}

.sidebar-link:hover {
  background: var(--surface-alt);
  color: var(--text);
  text-decoration: none;
}

.sidebar-link.active {
  background: var(--accent-tint);
  color: var(--accent);
  font-weight: 700;
  border-left-color: var(--accent);
}

.help-main {
  flex: 1;
  min-width: 0;
  max-width: 1100px;
  padding: 28px 32px 56px;
}

.container {
  max-width: 1280px;
  margin: 0 auto;
  padding: 28px 24px 56px;
}

.hero {
  background: var(--surface);
  border: 2px solid var(--border);
  border-radius: var(--radius);
  box-shadow: var(--shadow-sticker);
  padding: 24px;
  margin-bottom: 28px;
}

.hero-eyebrow {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  margin-bottom: 10px;
}

.hero h1 {
  margin: 0 0 10px;
  font-size: clamp(1.45rem, 2.5vw, 2rem);
  line-height: 1.2;
}

.hero-summary {
  margin: 0;
  color: var(--text-muted);
  font-size: 1rem;
  max-width: 78ch;
}

.hero-actions {
  margin-top: 16px;
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.cast-strip {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 18px;
  padding-top: 16px;
  border-top: 1px solid var(--border);
}

.cast-pill {
  display: inline-flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 12px;
  background: var(--surface-alt);
  border: 1px solid var(--border-strong);
  border-radius: var(--radius);
  font-size: 0.82rem;
}

.cast-pill strong { color: var(--accent); font-size: 0.86rem; }
.cast-pill span { color: var(--text-muted); }

.toc {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 16px;
}

.toc-link {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 10px;
  border-radius: 999px;
  background: var(--bg);
  border: 1px solid var(--border);
  color: var(--text-muted);
  font-size: 0.8rem;
  font-weight: 500;
}

.toc-link:hover {
  border-color: var(--chorus);
  color: var(--text);
  text-decoration: none;
}

.toc-num {
  color: var(--accent);
  font-family: 'JetBrains Mono', ui-monospace, monospace;
  font-weight: 700;
}

/* Reference Guide Content Components */
.ref-article { scroll-margin-top: 76px; }
.ref-article h2 { margin: 28px 0 12px; font-size: 1.3rem; }
.ref-article h3 { margin: 24px 0 10px; font-size: 1.1rem; color: var(--text); }
.ref-article p, .ref-article li { color: var(--text-muted); }
.ref-article ul { padding-left: 20px; }
.ref-article li { margin-bottom: 8px; }

.docs-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
  gap: 14px;
  margin: 16px 0 22px;
}

.docs-card {
  background: var(--surface);
  border: 2px solid var(--border);
  border-radius: var(--radius);
  padding: 16px;
  box-shadow: var(--shadow-sticker);
}

.docs-card-title {
  font-weight: 700;
  color: var(--text);
  margin-bottom: 6px;
  font-size: 0.98rem;
}

.docs-card-desc {
  margin: 0;
  font-size: 0.88rem;
  color: var(--text-muted);
}

.docs-steps {
  display: flex;
  flex-direction: column;
  gap: 14px;
  margin: 18px 0;
}

.docs-step-card {
  display: flex;
  gap: 14px;
  background: var(--surface);
  border: 2px solid var(--border);
  border-radius: var(--radius);
  padding: 16px;
}

.docs-step-number {
  flex-shrink: 0;
  width: 30px;
  height: 30px;
  border-radius: 50%;
  background: var(--accent);
  color: var(--ink-dark);
  font-weight: 800;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 0.86rem;
}

.docs-step-body { min-width: 0; flex: 1; }
.docs-step-body h4 { margin: 0 0 6px; font-size: 1rem; color: var(--text); }
.docs-step-body p { margin: 0; font-size: 0.9rem; color: var(--text-muted); }

.docs-callout {
  padding: 14px 18px;
  border-radius: var(--radius);
  margin: 18px 0;
  font-size: 0.9rem;
}

.docs-callout.tip {
  background: var(--live-tint);
  border: 1px solid var(--live-border);
  color: var(--live);
}

.docs-callout.note {
  background: var(--chorus-tint);
  border: 1px solid var(--chorus-border);
  color: var(--chorus);
}

.docs-code-block {
  background: var(--bg);
  border: 2px solid var(--border);
  border-radius: var(--radius);
  padding: 12px 14px;
  margin: 12px 0;
  overflow-x: auto;
}

.docs-code-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 10px;
  margin-bottom: 8px;
  padding-bottom: 6px;
  border-bottom: 1px solid var(--border);
  font-size: 0.78rem;
  color: var(--text-dim);
  font-family: 'JetBrains Mono', ui-monospace, monospace;
}

.docs-code-copy-btn {
  background: var(--surface-alt);
  border: 1px solid var(--border-strong);
  border-radius: var(--radius);
  color: var(--text-muted);
  font-size: 0.76rem;
  padding: 3px 9px;
  cursor: pointer;
}

.docs-code-copy-btn:hover { color: var(--text); border-color: var(--accent); }

.docs-code {
  margin: 0;
  font-family: 'JetBrains Mono', ui-monospace, monospace;
  font-size: 0.84rem;
  line-height: 1.55;
  color: var(--chorus);
  white-space: pre-wrap;
  overflow-wrap: break-word;
}

.docs-code code { background: none; padding: 0; color: inherit; }

.docs-tabs-header {
  display: flex;
  gap: 6px;
  margin-bottom: -2px;
}

.docs-tab-btn {
  background: var(--surface-alt);
  border: 1px solid var(--border);
  border-bottom: none;
  border-radius: var(--radius) var(--radius) 0 0;
  color: var(--text-muted);
  font-size: 0.8rem;
  font-weight: 600;
  padding: 6px 13px;
  cursor: pointer;
}

.docs-tab-btn.active {
  background: var(--bg);
  color: var(--accent);
  border-color: var(--border);
  border-top: 2px solid var(--accent);
}

.docs-endpoint-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 14px 0;
}

.docs-endpoint-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  padding: 10px 14px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  font-size: 0.85rem;
}

.method-badge {
  font-family: 'JetBrains Mono', ui-monospace, monospace;
  font-weight: 700;
  font-size: 0.72rem;
  padding: 2px 7px;
  border-radius: 4px;
  text-transform: uppercase;
}
.method-badge.get { background: var(--live-tint); color: var(--live); border: 1px solid var(--live-border); }
.method-badge.post { background: var(--chorus-tint); color: var(--chorus); border: 1px solid var(--chorus-border); }
.method-badge.patch { background: var(--warning-tint); color: var(--warning); border: 1px solid rgba(251, 146, 60, 0.45); }
.method-badge.delete { background: var(--error-tint); color: var(--error); border: 1px solid var(--error-border); }

.docs-endpoint-path {
  font-family: 'JetBrains Mono', ui-monospace, monospace;
  font-weight: 600;
  color: var(--text);
}

.docs-endpoint-scope {
  font-family: 'JetBrains Mono', ui-monospace, monospace;
  font-size: 0.74rem;
  padding: 1px 6px;
  border-radius: 4px;
  background: var(--surface-alt);
  color: var(--text-dim);
}

.docs-endpoint-desc { margin-left: auto; color: var(--text-muted); font-size: 0.82rem; }

.table-scroll { overflow-x: auto; margin: 14px 0; }
.docs-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.86rem;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius);
}
.docs-table th, .docs-table td {
  text-align: left;
  padding: 10px 12px;
  border-bottom: 1px solid var(--border);
  vertical-align: top;
}
.docs-table th {
  background: var(--surface-alt);
  color: var(--text);
  font-size: 0.76rem;
  text-transform: uppercase;
  letter-spacing: 0.05em;
}
.docs-table td { color: var(--text-muted); }

.docs-swagger-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  flex-wrap: wrap;
  background: var(--surface);
  border: 2px solid var(--chorus-border);
  border-radius: var(--radius);
  box-shadow: var(--shadow-sticker);
  padding: 16px 20px;
  margin: 18px 0;
}
.docs-swagger-info h4 { margin: 0 0 4px; color: var(--text); }
.docs-swagger-info p { margin: 0; font-size: 0.88rem; color: var(--text-muted); }
.docs-swagger-actions { display: flex; flex-wrap: wrap; gap: 8px; }

.docs-discord-card {
  margin-top: 22px;
  padding: 18px 20px;
  background: var(--discord-tint);
  border: 2px solid var(--discord-border);
  border-radius: var(--radius);
  box-shadow: var(--shadow-sticker);
}
.docs-discord-title { font-weight: 700; font-size: 1.05rem; color: var(--text); }
.docs-discord-sub { margin: 6px 0 12px; font-size: 0.9rem; color: var(--text-muted); }
.docs-discord-btn {
  background: var(--discord);
  border-color: var(--ink-dark);
  color: var(--ink-dark);
}
.docs-actions { display: flex; flex-wrap: wrap; gap: 10px; margin-top: 20px; }

/* Walkthrough Steps & Screenshots */
.step {
  margin-bottom: 28px;
  padding: 20px;
  background: var(--surface);
  border: 2px solid var(--border);
  border-radius: var(--radius);
  box-shadow: var(--shadow-sticker);
  scroll-margin-top: 76px;
}

.step-header { margin-bottom: 16px; }

.step-kicker {
  display: inline-block;
  font-family: 'JetBrains Mono', ui-monospace, monospace;
  font-size: 0.74rem;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.08em;
  color: var(--accent);
  margin-bottom: 4px;
}

.step-header h2 { margin: 0 0 6px; font-size: 1.2rem; }
.step-notes { margin: 0; color: var(--text-muted); font-size: 0.94rem; max-width: 82ch; }

.shot-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 16px;
  align-items: flex-start;
}

.shot {
  margin: 0;
  background: var(--bg);
  border: 2px solid var(--border);
  border-radius: var(--radius);
  overflow: hidden;
}

.shot-host, .shot-stage { flex: 1 1 480px; max-width: 640px; }
.shot-mobile { flex: 0 1 240px; max-width: 260px; }

.shot figcaption {
  padding: 9px 12px;
  border-bottom: 1px solid var(--border);
  background: var(--surface-alt);
  font-size: 0.82rem;
}

.shot-caption-top {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}

.shot .meta { color: var(--text-dim); font-size: 0.75rem; }

.shot .url {
  margin-top: 3px;
  color: var(--chorus);
  font-family: 'JetBrains Mono', ui-monospace, monospace;
  font-size: 0.72rem;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.shot-link { display: block; cursor: zoom-in; }
.shot-link:focus-visible,
.guide-thumb:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
}

.nav-btn:focus-visible,
.btn:focus-visible,
.toc-link:focus-visible,
.sidebar-link:focus-visible,
.lightbox-close:focus-visible,
.guide-body h3 a:focus-visible,
.docs-tab-btn:focus-visible,
.docs-code-copy-btn:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}

.shot img { display: block; width: 100%; height: auto; }

.walkthrough-footer {
  margin-top: 36px;
  padding-top: 20px;
  border-top: 2px solid var(--border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  flex-wrap: wrap;
}

.footer-nav-group { display: flex; gap: 12px; flex-wrap: wrap; }

/* Index & Related Walkthrough Cards */
.cast-intro {
  background: var(--surface-alt);
  border: 1px solid var(--chorus-border);
  border-radius: var(--radius);
  padding: 16px 20px;
  margin: 18px 0 28px;
  font-size: 0.92rem;
  color: var(--text-muted);
}

.cast-intro strong { color: var(--text); }

.category-section { margin-bottom: 34px; }
.category-title {
  margin: 0 0 14px;
  padding-bottom: 8px;
  border-bottom: 1px solid var(--border);
  font-size: 1.2rem;
  color: var(--text);
}

.card-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(290px, 1fr));
  gap: 18px;
}

.guide-card {
  display: flex;
  flex-direction: column;
  background: var(--surface);
  border: 2px solid var(--border);
  border-radius: var(--radius);
  box-shadow: var(--shadow-sticker);
  overflow: hidden;
  transition: border-color 150ms ease, transform 150ms ease;
}

.guide-card:hover {
  border-color: var(--accent);
  transform: translate(-1px, -1px);
}

.guide-thumb {
  display: block;
  aspect-ratio: 16 / 10;
  background: var(--bg);
  border-bottom: 1px solid var(--border);
  overflow: hidden;
}

.guide-thumb img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: top center;
}

.guide-body {
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  flex: 1;
}

.guide-body h3 { margin: 0; font-size: 1.03rem; color: var(--text); }
.guide-body p { margin: 0; font-size: 0.88rem; color: var(--text-muted); flex: 1; }

.guide-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 0.78rem;
  color: var(--text-dim);
}

.chip-row { display: flex; flex-wrap: wrap; gap: 6px; }
.chip {
  padding: 2px 8px;
  border-radius: 999px;
  font-size: 0.74rem;
  background: var(--surface-alt);
  border: 1px solid var(--border-strong);
  color: var(--text-muted);
}

/* Native Lightbox Dialog */
dialog.lightbox {
  max-width: min(94vw, 1360px);
  max-height: 92vh;
  padding: 0;
  border: 2px solid var(--border-strong);
  border-radius: var(--radius);
  background: var(--surface);
  color: var(--text);
  box-shadow: 0 20px 50px rgba(0, 0, 0, 0.75);
}

dialog.lightbox::backdrop {
  background: rgba(5, 5, 8, 0.84);
  backdrop-filter: blur(4px);
}

.lightbox-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
  background: var(--surface-alt);
  border-bottom: 1px solid var(--border);
  font-size: 0.88rem;
}

.lightbox-close {
  border: 1px solid var(--border-strong);
  background: var(--bg);
  color: var(--text);
  border-radius: var(--radius);
  padding: 4px 10px;
  cursor: pointer;
  font-weight: 600;
}

.lightbox-img {
  display: block;
  max-width: 100%;
  max-height: calc(92vh - 54px);
  width: auto;
  height: auto;
  margin: 0 auto;
}

/* Collapsible QA Findings (test-mode storyboard only) */
.qa-report {
  margin-bottom: 24px;
  background: var(--surface);
  border: 2px solid var(--border);
  border-radius: var(--radius);
  padding: 14px 18px;
}

.qa-report summary {
  cursor: pointer;
  font-weight: 700;
  color: var(--text);
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.qa-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 16px;
  margin: 12px 0;
  color: var(--text-muted);
  font-size: 0.85rem;
}

.qa-table {
  width: 100%;
  border-collapse: collapse;
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  overflow: hidden;
  font-size: 0.84rem;
}

.qa-table th, .qa-table td {
  text-align: left;
  padding: 8px 10px;
  border-bottom: 1px solid var(--border);
  vertical-align: top;
}

.qa-table th { background: var(--surface-alt); color: var(--text-muted); }

.pill {
  display: inline-block;
  padding: 2px 8px;
  border-radius: 999px;
  font-size: 0.72rem;
  font-weight: 700;
  text-transform: uppercase;
}
.pill-high { background: var(--error-tint); color: var(--error); }
.pill-medium { background: var(--warning-tint); color: var(--warning); }
.pill-info { background: var(--chorus-tint); color: var(--chorus); }

@media (max-width: 960px) {
  .help-layout { display: block; }
  .help-sidebar { display: none; }
  .help-mobile-nav { display: block; }
  .help-main { padding: 18px 16px 42px; }
}

@media (max-width: 720px) {
  .topbar { padding: 12px 16px; }
  .container { padding: 18px 14px 42px; }
  .shot-host, .shot-stage, .shot-mobile { flex: 1 1 100%; max-width: 100%; }
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

@media (prefers-reduced-motion: reduce) {
  .guide-card { transition: none; }
  .guide-card:hover { transform: none; }
}
`
}

export function getWalkthroughJs() {
  return `(() => {
  // 1. Progressive-enhancement lightbox for screenshot links
  const links = document.querySelectorAll('a.shot-link');
  if (links.length && typeof HTMLDialogElement !== 'undefined') {
    const dialog = document.createElement('dialog');
    dialog.className = 'lightbox';
    dialog.setAttribute('aria-labelledby', 'lightbox-caption');
    dialog.innerHTML =
      '<div class="lightbox-bar"><strong id="lightbox-caption" class="lightbox-caption"></strong>' +
      '<button type="button" class="lightbox-close" aria-label="Close preview">Close</button></div>' +
      '<img class="lightbox-img" alt="" />';
    document.body.appendChild(dialog);

    const captionEl = dialog.querySelector('.lightbox-caption');
    const imgEl = dialog.querySelector('.lightbox-img');
    const closeBtn = dialog.querySelector('.lightbox-close');
    let lastTrigger = null;

    const closeDialog = () => {
      if (dialog.open) dialog.close();
      if (lastTrigger && typeof lastTrigger.focus === 'function') lastTrigger.focus();
    };

    closeBtn.addEventListener('click', closeDialog);
    dialog.addEventListener('click', (e) => {
      if (e.target === dialog) closeDialog();
    });
    dialog.addEventListener('cancel', () => {
      if (lastTrigger && typeof lastTrigger.focus === 'function') {
        requestAnimationFrame(() => lastTrigger.focus());
      }
    });

    links.forEach((link) => {
      link.addEventListener('click', (e) => {
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
        const img = link.querySelector('img');
        if (!img) return;
        e.preventDefault();
        lastTrigger = link;
        imgEl.src = link.getAttribute('href') || img.src;
        imgEl.alt = img.alt || '';
        captionEl.textContent = img.alt || 'Screenshot preview';
        dialog.showModal();
        closeBtn.focus();
      });
    });
  }

  // 2. Sidebar filter across Reference Guides & Visual Walkthroughs
  document.querySelectorAll('.sidebar-search').forEach((input) => {
    const navRoot = input.closest('aside, details');
    if (!navRoot) return;
    input.addEventListener('input', () => {
      const q = input.value.trim().toLowerCase();
      navRoot.querySelectorAll('.sidebar-group').forEach((group) => {
        let visibleCount = 0;
        group.querySelectorAll('.sidebar-link').forEach((link) => {
          const match = !q || (link.textContent || '').toLowerCase().includes(q);
          const li = link.closest('li') || link;
          li.hidden = !match;
          if (match) visibleCount++;
        });
        group.hidden = visibleCount === 0;
      });
    });
  });

  // 3. Copy-to-clipboard buttons for endpoints & code snippets
  document.querySelectorAll('[data-copy]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const text = btn.dataset.copy || '';
      if (!navigator.clipboard || !text) return;
      navigator.clipboard.writeText(text).then(() => {
        const prev = btn.textContent;
        btn.textContent = 'Copied!';
        setTimeout(() => { btn.textContent = prev; }, 1800);
      }).catch(() => {});
    });
  });

  // 4. Accessible code sample language tabs
  document.querySelectorAll('[data-code-tabs]').forEach((tabs) => {
    const buttons = tabs.querySelectorAll('[role="tab"]');
    const panels = tabs.querySelectorAll('[role="tabpanel"]');
    buttons.forEach((btn) => {
      btn.addEventListener('click', () => {
        const targetId = btn.dataset.tabTarget;
        buttons.forEach((b) => {
          const active = b === btn;
          b.classList.toggle('active', active);
          b.setAttribute('aria-selected', active ? 'true' : 'false');
        });
        panels.forEach((panel) => {
          panel.hidden = panel.id !== targetId;
        });
      });
    });
  });
})();
`
}
