// Pure Help Center HTML rendering: no filesystem, no browser, no Playwright.
// Shared by the web build (build.js / plugin.js) and the vignette runner's storyboard report.
import { REFERENCE_PAGES, REFERENCE_SLUGS, SHORT_WALKTHROUGH_TITLES } from './reference-pages.js'
import { getWalkthroughCss } from './styles.js'

export const CATEGORY_ORDER = [
  'Getting Started',
  'Host Operations',
  'Queue & Rotation',
  'Venue Hardware',
  'Singer Features',
  'Account & Privacy',
]

export const SITE_ORIGIN = 'https://micup.live'
export const HELP_ROOT_PATH = '/docs/help/'
const HELP_INDEX_DESCRIPTION =
  'Guides and visual walkthroughs for MicUp.live: run a karaoke night as a host, manage songbooks, and request songs as a singer.'

export function helpCanonicalPath(slug) {
  return !slug || slug === 'index' ? HELP_ROOT_PATH : `${HELP_ROOT_PATH}${slug}.html`
}

export function truncateDescription(text, max = 160) {
  const clean = String(text ?? '').replace(/\s+/g, ' ').trim()
  if (clean.length <= max) return clean
  const cut = clean.slice(0, max - 1)
  return `${cut.slice(0, cut.lastIndexOf(' ')).replace(/[\s,;:.-]+$/, '')}…`
}

function renderHelpHeadMeta({ title, description, slug }) {
  const url = `${SITE_ORIGIN}${helpCanonicalPath(slug)}`
  const desc = escapeHtml(truncateDescription(description || HELP_INDEX_DESCRIPTION))
  const safeTitle = escapeHtml(title)
  return `<meta name="description" content="${desc}" />
  <link rel="canonical" href="${url}" />
  <link rel="icon" type="image/svg+xml" href="/favicon.svg" />
  <link rel="icon" type="image/png" sizes="192x192" href="/icon-192.png" />
  <link rel="apple-touch-icon" sizes="180x180" href="/apple-touch-icon.png" />
  <meta property="og:type" content="website" />
  <meta property="og:site_name" content="MicUp.live" />
  <meta property="og:title" content="${safeTitle}" />
  <meta property="og:description" content="${desc}" />
  <meta property="og:url" content="${url}" />
  <meta property="og:image" content="${SITE_ORIGIN}/og-image.png" />
  <meta name="twitter:card" content="summary_large_image" />`
}

export function renderSitemapXml(entries = []) {
  const sorted = [...entries].sort((a, b) => (a.order ?? 999) - (b.order ?? 999))
  const paths = [
    '/',
    '/why',
    helpCanonicalPath('index'),
    ...REFERENCE_PAGES.map((p) => helpCanonicalPath(p.slug)),
    ...sorted.map((e) => helpCanonicalPath(e.slug)),
  ]
  const urls = paths.map((loc) => `  <url><loc>${SITE_ORIGIN}${loc}</loc></url>`).join('\n')
  return `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
${urls}
</urlset>
`
}

export function escapeHtml(str) {
  return String(str ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

/**
 * Normalize a browser URL into a clean relative route for documentation.
 * Strips origin, replaces dynamic event/songbook/token IDs with readable placeholders,
 * and keeps human-friendly join codes and page slugs intact.
 */
export function sanitizeDisplayUrl(rawUrl) {
  if (!rawUrl || rawUrl === 'about:blank') return '/'
  let parsed
  try {
    parsed = new URL(rawUrl, 'https://micup.live')
  } catch {
    return '/'
  }

  let pathname = parsed.pathname || '/'
  pathname = pathname
    .replace(/^(\/stage\/event\/)[^/]+$/, '$1:id')
    .replace(/^(\/stage\/)(?!event\/)[^/]+$/, '$1:id')
    .replace(/^(\/kiosk\/event\/)[^/]+$/, '$1:id')
    .replace(/^(\/event\/)[^/]+$/, '$1:id')
    .replace(/^(\/kj\/queue\/event\/)[^/]+$/, '$1:id')
    .replace(/^(\/kj\/queue\/)(?!event\/)[^/]+$/, '$1:id')
    .replace(/^(\/events\/)[^/]+/, '$1:id')
    .replace(/^(\/book\/)(?:sb_[a-zA-Z0-9_-]+|[0-9a-f-]{16,})$/, '$1:id')
    .replace(/^\/no-such-page-[^/]+$/, '/no-such-page')

  const params = new URLSearchParams(parsed.search)
  if (params.has('id')) params.set('id', ':id')
  if (params.has('token')) params.set('token', ':token')
  const search = params.toString()
  // Decode colons in :id / :token placeholders so routes read naturally.
  const cleanSearch = search ? `?${search.replace(/%3A/gi, ':')}` : ''
  return `${pathname}${cleanSearch}`
}

export function selectPreviewShot(steps = []) {
  for (const step of steps) {
    for (const shot of step.shots || []) {
      if (shot.role === 'host' || shot.role === 'stage') return shot
    }
  }
  for (const step of steps) {
    if (step.shots?.length) return step.shots[0]
  }
  return null
}

function renderCastStrip(cast = []) {
  if (!Array.isArray(cast) || cast.length === 0) return ''
  const items = cast
    .map((member) => {
      const name = escapeHtml(member.name)
      const role = member.role ? ` (${escapeHtml(member.role)})` : ''
      const desc = member.description ? `<span>${escapeHtml(member.description)}</span>` : ''
      return `<div class="cast-pill"><strong>${name}${role}</strong>${desc}</div>`
    })
    .join('\n')
  return `<div class="cast-strip" aria-label="Cast of characters">\n${items}\n</div>`
}

function renderQaSection(report) {
  const findings = report.findings || []
  const findingsRows = findings.length
    ? findings
        .map(
          (f) => `<tr>
            <td><span class="pill pill-${escapeHtml(f.severity)}">${escapeHtml(f.severity)}</span></td>
            <td>#${Number(f.beat) || 0}</td>
            <td><code>${escapeHtml(f.actor)}</code></td>
            <td><code>${escapeHtml(f.category)}</code></td>
            <td>${escapeHtml(f.message)}</td>
          </tr>`
        )
        .join('\n')
    : `<tr><td colspan="5">No automated errors or layout overflows detected.</td></tr>`

  const hasFindings = findings.length > 0
  return `<details class="qa-report"${hasFindings ? ' open' : ''}>
    <summary>
      <span>Test Diagnostics</span>
      <span class="pill pill-info">${Number(report.summary.beats) || 0} steps</span>
      <span class="pill pill-high">${Number(report.summary.high) || 0} high</span>
      <span class="pill pill-medium">${Number(report.summary.medium) || 0} medium</span>
      <span class="pill pill-info">${Number(report.summary.info) || 0} info</span>
    </summary>
    <div class="qa-meta">
      <span>Target: <strong>${escapeHtml(report.baseUrl)}</strong></span>
      <span>Started: ${escapeHtml(report.startedAt)}</span>
      <span>Finished: ${escapeHtml(report.finishedAt)}</span>
    </div>
    <table class="qa-table">
      <thead><tr><th>Severity</th><th>Step</th><th>Actor</th><th>Category</th><th>Detail</th></tr></thead>
      <tbody>${findingsRows}</tbody>
    </table>
  </details>`
}

export function defaultDimensionsForRole(role) {
  if (role === 'host') return { width: 1440, height: 900 }
  if (role === 'stage') return { width: 1280, height: 720 }
  return { width: 390, height: 844 }
}

function renderHelpSidebarInner(activeSlug, entries = []) {
  const sortedEntries = [...entries].sort((a, b) => (a.order ?? 999) - (b.order ?? 999))
  const linkItem = (href, label, slug) => {
    const isActive = slug === activeSlug
    return `<li><a class="sidebar-link${isActive ? ' active' : ''}" href="${escapeHtml(href)}"${
      isActive ? ' aria-current="page"' : ''
    }>${escapeHtml(label)}</a></li>`
  }

  const refItems = REFERENCE_PAGES.map((p) => linkItem(`./${p.slug}.html`, p.title, p.slug)).join('\n')
  const wtItems = sortedEntries
    .map((e) => linkItem(`./${e.slug}.html`, SHORT_WALKTHROUGH_TITLES[e.slug] || e.title, e.slug))
    .join('\n')

  return `
    <input type="search" class="sidebar-search" placeholder="Filter help pages..." aria-label="Filter help pages" />
    <div class="sidebar-group">
      <div class="sidebar-heading">Overview</div>
      <ul class="sidebar-list">
        ${linkItem('./', 'Help Center Home', 'index')}
      </ul>
    </div>
    <div class="sidebar-group">
      <div class="sidebar-heading">Reference Guides</div>
      <ul class="sidebar-list">
        ${refItems}
      </ul>
    </div>
    <div class="sidebar-group">
      <div class="sidebar-heading">Visual Walkthroughs</div>
      <ul class="sidebar-list">
        ${wtItems}
      </ul>
    </div>
  `
}

function renderHelpPageShell({ title, description, activeSlug, entries = [], mainHtml }) {
  const sidebarInner = renderHelpSidebarInner(activeSlug, entries)
  return `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>${escapeHtml(title)}</title>
  ${renderHelpHeadMeta({ title, description, slug: activeSlug })}
  <link rel="stylesheet" href="./walkthrough.css" />
</head>
<body>
  <header class="topbar">
    <a class="topbar-brand" href="/">
      <span>MicUp.live</span>
      <span class="badge">Help Center</span>
    </a>
    <nav class="topbar-nav" aria-label="Help navigation">
      <a class="nav-btn" href="./">Help Home</a>
      <a class="nav-btn" href="/swagger.html">Swagger API</a>
      <a class="nav-btn" href="/">Open App</a>
    </nav>
  </header>

  <div class="help-layout">
    <aside class="help-sidebar" aria-label="Help documentation sidebar">
      ${sidebarInner}
    </aside>
    <main class="help-main" id="top">
      <details class="help-mobile-nav">
        <summary>Browse All Help Pages</summary>
        ${sidebarInner}
      </details>
      ${mainHtml}
    </main>
  </div>
  <script src="./walkthrough.js" defer></script>
</body>
</html>
`
}

function renderWalkthroughCardsGrid(items = [], { markFirstPriority = false } = {}) {
  let seenFirst = !markFirstPriority
  return items
    .map((item) => {
      const priorityAttr = !seenFirst ? ' fetchpriority="high"' : ' loading="lazy"'
      seenFirst = true
      const castChips = (item.cast || [])
        .slice(0, 5)
        .map((c) => `<span class="chip">${escapeHtml(c.name)}</span>`)
        .join('')
      const previewWidth = Number(item.previewWidth) || 1440
      const previewHeight = Number(item.previewHeight) || 900
      const stepCount = Number(item.stepCount) || 0
      const thumbHtml = item.previewImage
        ? `<a class="guide-thumb" href="./${escapeHtml(item.slug)}.html" aria-label="${escapeHtml(item.title)} screenshot preview">
            <img src="${escapeHtml(item.previewImage)}" alt="${escapeHtml(item.title)} preview" width="${previewWidth}" height="${previewHeight}"${priorityAttr} />
          </a>`
        : ''

      return `<article class="guide-card">
        ${thumbHtml}
        <div class="guide-body">
          <div class="guide-meta">
            <span class="badge badge-cyan">${escapeHtml(item.category)}</span>
            <span>${stepCount} steps</span>
          </div>
          <h3><a href="./${escapeHtml(item.slug)}.html">${escapeHtml(item.title)}</a></h3>
          <p>${escapeHtml(item.summary)}</p>
          <div class="chip-row">${castChips}</div>
          <div>
            <a class="nav-btn" href="./${escapeHtml(item.slug)}.html">Read Walkthrough<span class="sr-only">: ${escapeHtml(item.title)}</span> <span aria-hidden="true">→</span></a>
          </div>
        </div>
      </article>`
    })
    .join('\n')
}

export function renderWalkthroughHtml(
  report,
  { mode = 'test', meta = {}, nav = null, assetMap = null, allEntries = null } = {}
) {
  const isDocs = mode === 'docs'
  const effectiveMeta = { ...(report.meta || {}), ...(meta || {}) }
  const title = effectiveMeta.title || report.vignette
  const category = effectiveMeta.category || 'Workflow Walkthrough'
  const summary = effectiveMeta.summary || ''
  const cast = effectiveMeta.cast || []
  const beats = report.beats || []

  const tocHtml = beats.length
    ? `<nav class="toc" aria-label="Walkthrough steps">
        ${beats
          .map((b) => {
            const stepNum = Number(b.index) || 0
            return `<a class="toc-link" href="#step-${stepNum}"><span class="toc-num">${String(stepNum).padStart(2, '0')}</span><span>${escapeHtml(b.title)}</span></a>`
          })
          .join('\n')}
      </nav>`
    : ''

  let seenFirstImage = false
  const stepsHtml = beats
    .map((beat) => {
      const stepNum = Number(beat.index) || 0
      const cards = (beat.shots || [])
        .map((shot) => {
          const src = assetMap?.get(shot.file) || shot.file
          const dims =
            shot.width && shot.height
              ? { width: Number(shot.width) || 1440, height: Number(shot.height) || 900 }
              : defaultDimensionsForRole(shot.role)
          const priorityAttr = !seenFirstImage ? ' fetchpriority="high"' : ' loading="lazy"'
          seenFirstImage = true
          const displayRoute = isDocs ? sanitizeDisplayUrl(shot.url) : shot.url
          const viewportTag = shot.role === 'mobile' ? 'Mobile view' : shot.role === 'stage' ? 'TV display' : 'Desktop view'
          const authTag = shot.authenticated ? 'signed in' : 'guest / public'

          return `<figure class="shot shot-${escapeHtml(shot.role)}">
            <figcaption>
              <div class="shot-caption-top">
                <strong>${escapeHtml(shot.label)}</strong>
                <span class="meta">${escapeHtml(viewportTag)} · ${escapeHtml(authTag)}</span>
              </div>
              <div class="url">${escapeHtml(displayRoute)}</div>
            </figcaption>
            <a class="shot-link" href="${escapeHtml(src)}">
              <img src="${escapeHtml(src)}" alt="${escapeHtml(beat.title)} — ${escapeHtml(shot.label)}" width="${dims.width}" height="${dims.height}"${priorityAttr} />
            </a>
          </figure>`
        })
        .join('\n')

      return `<section class="step" id="step-${stepNum}">
        <div class="step-header">
          <span class="step-kicker">Step ${stepNum}</span>
          <h2>${escapeHtml(beat.title)}</h2>
          ${beat.notes ? `<p class="step-notes">${escapeHtml(beat.notes)}</p>` : ''}
        </div>
        <div class="shot-grid">${cards}</div>
      </section>`
    })
    .join('\n')

  const refLinkHtml =
    isDocs && effectiveMeta.docsSection && REFERENCE_SLUGS.has(effectiveMeta.docsSection)
      ? `<div class="hero-actions">
          <a class="nav-btn" href="./${escapeHtml(effectiveMeta.docsSection)}.html">Related Reference Guide →</a>
        </div>`
      : ''

  const footerNav = isDocs
    ? `<footer class="walkthrough-footer">
        <div class="footer-nav-group">
          ${nav?.prev ? `<a class="nav-btn" href="./${escapeHtml(nav.prev.slug)}.html">← ${escapeHtml(nav.prev.title)}</a>` : ''}
          ${nav?.next ? `<a class="nav-btn" href="./${escapeHtml(nav.next.slug)}.html">${escapeHtml(nav.next.title)} →</a>` : ''}
        </div>
        <div class="footer-nav-group">
          <a class="nav-btn" href="./">Help Center Home</a>
        </div>
      </footer>`
    : ''

  const articleHtml = `
    ${isDocs ? '' : renderQaSection(report)}
    <section class="hero">
      <div class="hero-eyebrow">
        <span class="badge badge-cyan">${escapeHtml(category)}</span>
        <span class="badge">${beats.length} Steps</span>
      </div>
      <h1>${escapeHtml(title)}</h1>
      ${summary ? `<p class="hero-summary">${escapeHtml(summary)}</p>` : ''}
      ${refLinkHtml}
      ${renderCastStrip(cast)}
      ${tocHtml}
    </section>

    ${stepsHtml}
    ${footerNav}
  `

  if (isDocs) {
    return renderHelpPageShell({
      title: `${title} — MicUp.live Help`,
      description: summary,
      activeSlug: report.vignette,
      entries: allEntries || [],
      mainHtml: articleHtml,
    })
  }

  return `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>${escapeHtml(title)} — MicUp.live Test Storyboard</title>
  <style>
${getWalkthroughCss()}
  </style>
</head>
<body>
  <header class="topbar">
    <a class="topbar-brand" href="#top">
      <span>MicUp.live</span>
      <span class="badge">Workflow Walkthrough</span>
    </a>
    <nav class="topbar-nav" aria-label="Run navigation">
      <span class="badge badge-cyan">Test Storyboard</span>
    </nav>
  </header>
  <main class="container" id="top">
    ${articleHtml}
  </main>
</body>
</html>
`
}

export function renderReferencePageHtml(page, entries = [], nav = null) {
  const bySlug = new Map(entries.map((e) => [e.slug, e]))
  const related = (page.relatedWalkthroughs || []).map((slug) => bySlug.get(slug)).filter(Boolean)

  const relatedHtml = related.length
    ? `<section class="category-section" aria-labelledby="related-walkthroughs-heading">
        <h2 id="related-walkthroughs-heading" class="category-title">See It in Action — Related Walkthroughs</h2>
        <div class="card-grid">
          ${renderWalkthroughCardsGrid(related, { markFirstPriority: true })}
        </div>
      </section>`
    : ''

  const footerNav = `<footer class="walkthrough-footer">
    <div class="footer-nav-group">
      ${nav?.prev ? `<a class="nav-btn" href="./${escapeHtml(nav.prev.slug)}.html">← ${escapeHtml(nav.prev.title)}</a>` : ''}
      ${nav?.next ? `<a class="nav-btn" href="./${escapeHtml(nav.next.slug)}.html">${escapeHtml(nav.next.title)} →</a>` : ''}
    </div>
    <div class="footer-nav-group">
      <a class="nav-btn" href="./">Help Center Home</a>
    </div>
  </footer>`

  const mainHtml = `
    <article id="${escapeHtml(page.slug)}" class="ref-article">
      <section class="hero">
        <div class="hero-eyebrow">
          <span class="badge badge-cyan">${escapeHtml(page.group)}</span>
          <span class="badge">${escapeHtml(page.audience)}</span>
        </div>
        <h1>${escapeHtml(page.title)}</h1>
        <p class="hero-summary">${escapeHtml(page.summary)}</p>
      </section>
      ${page.bodyHtml}
    </article>
    ${relatedHtml}
    ${footerNav}
  `

  return renderHelpPageShell({
    title: `${page.title} — MicUp.live Help`,
    description: page.summary,
    activeSlug: page.slug,
    entries,
    mainHtml,
  })
}

export function renderWalkthroughIndexHtml(entries = []) {
  const sorted = [...entries].sort((a, b) => (a.order ?? 999) - (b.order ?? 999))
  const categories = CATEGORY_ORDER.filter((cat) => sorted.some((e) => e.category === cat))
  for (const e of sorted) {
    if (e.category && !categories.includes(e.category)) categories.push(e.category)
  }

  const refCardsHtml = REFERENCE_PAGES.map(
    (p) => `<article class="docs-card">
      <div class="guide-meta">
        <span class="badge badge-cyan">${escapeHtml(p.group)}</span>
        <span>${escapeHtml(p.audience)}</span>
      </div>
      <h3 style="margin:8px 0 6px;font-size:1rem;"><a href="./${escapeHtml(p.slug)}.html">${escapeHtml(p.title)}</a></h3>
      <p class="docs-card-desc">${escapeHtml(p.summary)}</p>
    </article>`
  ).join('\n')

  let isFirstThumbOnPage = true
  const walkthroughSectionsHtml = categories
    .map((category) => {
      const items = sorted.filter((e) => e.category === category)
      const cardsHtml = renderWalkthroughCardsGrid(items, { markFirstPriority: isFirstThumbOnPage })
      isFirstThumbOnPage = false
      return `<section class="category-section">
        <h3 class="category-title">${escapeHtml(category)}</h3>
        <div class="card-grid">${cardsHtml}</div>
      </section>`
    })
    .join('\n')

  const mainHtml = `
    <section class="hero">
      <div class="hero-eyebrow">
        <span class="badge badge-cyan">Help Center &amp; Field Manual</span>
        <span class="badge">${REFERENCE_PAGES.length} Reference Guides · ${sorted.length} Walkthroughs</span>
      </div>
      <h1>MicUp.live Help Center</h1>
      <p class="hero-summary">
        Everything you need to run MicUp.live: reference guides for catalog imports, live rotation, OpenKJ, VirtualDJ,
        the Developer REST API, and step-by-step visual walkthroughs captured from real browser sessions.
      </p>
      <div class="hero-actions">
        <a class="btn btn-primary" href="./quickstart.html">Quick Start Guide →</a>
        <a class="btn btn-secondary" href="./singers.html">For Singers</a>
        <a class="btn btn-secondary" href="./developer-api.html">Developer API</a>
      </div>
    </section>

    <section class="category-section" aria-labelledby="reference-guides-heading">
      <h2 id="reference-guides-heading" class="category-title">Quick Start &amp; Reference Guides</h2>
      <div class="docs-grid">
        ${refCardsHtml}
      </div>
    </section>

    <section class="category-section" aria-labelledby="visual-walkthroughs-heading">
      <h2 id="visual-walkthroughs-heading" class="category-title">Visual Workflow Walkthroughs</h2>
      <div class="cast-intro">
        <strong>Meet the recurring cast:</strong> Just like Alice, Bob, and Charlie in classic security guides,
        every walkthrough follows <strong>KJ Trent</strong> at the host booth alongside singers
        <strong>Alice</strong> (signed-in regular), <strong>Bob</strong> (walk-in guest), <strong>Charlie</strong>,
        <strong>Dave</strong>, <strong>Eve</strong>, <strong>Frank</strong>, <strong>Grace</strong>, and <strong>Heidi</strong>.
      </div>
      ${walkthroughSectionsHtml}
    </section>
  `

  return renderHelpPageShell({
    title: 'MicUp.live Help Center & Workflow Walkthroughs',
    activeSlug: 'index',
    entries: sorted,
    mainHtml,
  })
}
