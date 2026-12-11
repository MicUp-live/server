import assert from 'node:assert/strict'
import { EventEmitter } from 'node:events'
import fs from 'node:fs/promises'
import os from 'node:os'
import path from 'node:path'
import test from 'node:test'
import { hostDeleteEventViaApi } from '../lib/micup.mjs'
import { hasFailingFindings, VignetteRunner } from '../lib/runner.mjs'
import { renderHelpCenterFiles } from '../../../web/scripts/help-center/build.js'
import {
  renderWalkthroughHtml,
  renderWalkthroughIndexHtml,
  sanitizeDisplayUrl,
} from '../../../web/scripts/help-center/render.js'
import { publishWalkthrough, refreshPublishedManifest } from '../lib/publish-docs.mjs'
import { blockNonLocalRequests, cleanupTemporaryAccount } from '../vignettes/account-privacy.mjs'

test('high and medium findings fail a run, while informational findings do not', () => {
  assert.equal(hasFailingFindings([]), false)
  assert.equal(hasFailingFindings([{ severity: 'info' }]), false)
  assert.equal(hasFailingFindings([{ severity: 'medium' }]), true)
  assert.equal(hasFailingFindings([{ severity: 'high' }]), true)
})

test('report includes HTTP failures whose response body is still being read', async (t) => {
  const outDir = await fs.mkdtemp(path.join(os.tmpdir(), 'micup-vignette-test-'))
  t.after(async () => {
    await fs.unlink(path.join(outDir, 'findings.json'))
    await fs.unlink(path.join(outDir, 'storyboard.html'))
    await fs.rmdir(outDir)
  })
  const runner = new VignetteRunner({ baseUrl: 'http://localhost', outDir })
  const page = new EventEmitter()
  page.url = () => 'http://localhost/event'
  const actor = { id: 'singer', authenticated: false, page }
  runner._attachDiagnostics(actor)

  let releaseBody
  const body = new Promise((resolve) => { releaseBody = resolve })
  page.emit('response', {
    status: () => 503,
    url: () => 'http://localhost/api/v1/events',
    request: () => ({ method: () => 'GET' }),
    text: () => body,
  })
  const reportPromise = runner.writeReport()
  releaseBody('unavailable')
  const { report } = await reportPromise
  assert.equal(report.summary.high, 1)
  assert.equal(hasFailingFindings(report.findings), true)
  assert.match(report.findings[0].message, /503.*unavailable/)
})

test('response diagnostics use the actor’s current authentication state', async () => {
  const runner = new VignetteRunner({ baseUrl: 'http://localhost', outDir: '.' })
  const actor = { id: 'singer', authenticated: false, page: { url: () => 'http://localhost/' } }
  const response = {
    status: () => 401,
    url: () => 'http://localhost/api/v1/auth/me',
    request: () => ({ method: () => 'GET' }),
    text: async () => '',
  }
  await runner._inspectResponse(actor, response)
  assert.equal(runner.findings.length, 0)
  actor.authenticated = true
  await runner._inspectResponse(actor, response)
  assert.equal(runner.findings[0].severity, 'medium')
})

test('admission policy rejections are reported as expected informational findings', async () => {
  const runner = new VignetteRunner({ baseUrl: 'http://localhost', outDir: '.' })
  const actor = { id: 'singer', authenticated: true, page: { url: () => 'http://localhost/event' } }
  for (const [status, error] of [[409, 'max_active_limit'], [429, 'submission_cooldown']]) {
    await runner._inspectResponse(actor, {
      status: () => status,
      url: () => 'http://localhost/api/v1/events/event-1/requests',
      request: () => ({ method: () => 'POST' }),
      text: async () => JSON.stringify({ error }),
    })
  }
  assert.equal(runner.findings.length, 2)
  assert.ok(runner.findings.every(({ severity, category }) =>
    severity === 'info' && category === 'admission.expected_rejection'
  ))
  assert.equal(hasFailingFindings(runner.findings), false)
})

test('a songbook with no prior import reports the expected empty job lookup as informational', async () => {
  const runner = new VignetteRunner({ baseUrl: 'http://localhost', outDir: '.' })
  const page = new EventEmitter()
  page.url = () => 'http://localhost/kj/songbooks'
  const actor = { id: 'host', authenticated: true, page }
  runner._attachDiagnostics(actor)
  page.emit('console', {
    type: () => 'error',
    text: () => 'Failed to load resource: the server responded with a status of 404 (Not Found)',
  })
  assert.equal(runner.findings.length, 0)
  await runner._inspectResponse(actor, {
    status: () => 404,
    url: () => 'http://localhost/api/v1/songbooks/book-1/import-jobs/latest',
    request: () => ({ method: () => 'GET' }),
    text: async () => 'no import job\n',
  })
  assert.equal(runner.findings.length, 1)
  assert.equal(runner.findings[0].severity, 'info')
  assert.equal(runner.findings[0].category, 'import.no_prior_job')
  assert.equal(hasFailingFindings(runner.findings), false)
})

test('account deletion failure diagnostics never include recovery tokens', async () => {
  const runner = new VignetteRunner({ baseUrl: 'http://localhost', outDir: '.' })
  const actor = { id: 'host', authenticated: true, page: { url: () => 'http://localhost/' } }
  await runner._inspectResponse(actor, {
    status: () => 500,
    url: () => 'http://localhost/api/v1/auth/me',
    request: () => ({ method: () => 'DELETE' }),
    text: async () => JSON.stringify({ detail: 'failed', deletion_token: 'sensitive-token' }),
  })
  assert.equal(runner.findings[0].severity, 'high')
  assert.doesNotMatch(JSON.stringify(runner.findings), /sensitive-token/)
})

test('account privacy blocks nonlocal browser requests', async () => {
  let handler
  const blockedOrigins = new Set()
  await blockNonLocalRequests({ route: async (_pattern, fn) => { handler = fn } }, blockedOrigins)
  let action
  const route = (url) => ({
    request: () => ({ url: () => url }),
    continue: async () => { action = 'continued' },
    abort: async () => { action = 'aborted' },
  })
  await handler(route('http://127.0.0.1:8080/api/v1/auth/register'))
  assert.equal(action, 'continued')
  await handler(route('https://remote.example/api/v1/auth/register'))
  assert.equal(action, 'aborted')
  assert.deepEqual([...blockedOrigins], ['https://remote.example'])
})

test('temporary account cleanup retries with deletion recovery token, not refresh', async () => {
  const originalFetch = globalThis.fetch
  const calls = []
  globalThis.fetch = async (url, options) => {
    calls.push({ url, options })
    return { ok: true, status: 204 }
  }
  try {
    const result = await cleanupTemporaryAccount({ evaluate: (fn, arg) => fn(arg) }, 'recovery-token')
    assert.equal(result.status, 204)
    assert.equal(calls.length, 1)
    assert.equal(calls[0].url, '/api/v1/auth/me')
    assert.equal(calls[0].options.headers['X-Deletion-Token'], 'recovery-token')
    assert.equal(calls[0].options.headers.Authorization, undefined)
  } finally {
    globalThis.fetch = originalFetch
  }
})

test('intentional offline errors are suppressed only while the actor is offline', () => {
  const runner = new VignetteRunner({ baseUrl: 'http://localhost', outDir: '.' })
  const page = new EventEmitter()
  page.url = () => 'http://localhost/event'
  const actor = { id: 'singer', authenticated: false, expectedOffline: true, page }
  runner._attachDiagnostics(actor)
  const message = {
    type: () => 'error',
    text: () => 'Failed to load resource: net::ERR_INTERNET_DISCONNECTED',
  }
  page.emit('console', message)
  assert.equal(runner.findings.length, 0)
  actor.expectedOffline = false
  page.emit('console', message)
  assert.equal(runner.findings.length, 1)
  assert.equal(runner.findings[0].category, 'console.error')
})

test('temporary event cleanup surfaces failed deletes', async () => {
  const host = { page: { evaluate: async () => ({ ok: false, status: 500, body: 'unavailable' }) } }
  await assert.rejects(hostDeleteEventViaApi(host, 'event-1'), /event-1 \(500\): unavailable/)
})

test('declared expected failures are not findings, and only for the declared actor and URL', async () => {
  const runner = new VignetteRunner({ baseUrl: 'http://localhost', outDir: '.' })
  const visitor = { id: 'visitor', authenticated: true, page: { url: () => 'http://localhost/verify-email' } }
  const other = { id: 'other', authenticated: true, page: { url: () => 'http://localhost/' } }
  const response = {
    status: () => 400,
    url: () => 'http://localhost/api/v1/auth/verify-email',
    request: () => ({ method: () => 'POST' }),
    text: async () => 'invalid token',
  }
  const clear = runner.expectFailure({ actor: 'visitor', method: 'post', status: 400, url: /\/auth\/verify-email$/ })
  await runner._inspectResponse(visitor, response)
  await runner._inspectResponse(other, response)
  assert.deepEqual(runner.findings.map((f) => [f.actor, f.severity, f.category]), [
    ['other', 'medium', 'http.400'],
  ])
  assert.equal(runner._matchExpectedConsole('visitor', 'Failed to load resource: the server responded with a status of 400 (Bad Request)'), true)
  assert.equal(runner._matchExpectedConsole('visitor', '[MicUp API] POST /auth/verify-email -> 400: invalid'), true)
  assert.equal(runner._matchExpectedConsole('visitor', '[MicUp API] POST /auth/login -> 400: invalid'), false)
  clear()
  await runner._inspectResponse(visitor, response)
  assert.equal(runner.findings.at(-1).category, 'http.400')
})

test('sanitizeDisplayUrl strips origins and normalizes dynamic IDs while preserving join codes', () => {
  assert.equal(sanitizeDisplayUrl('http://localhost:3000/e/NEON482'), '/e/NEON482')
  assert.equal(sanitizeDisplayUrl('https://micup.live/stage/event/123e4567-e89b-12d3-a456-426614174000'), '/stage/event/:id')
  assert.equal(sanitizeDisplayUrl('http://localhost:3000/kj/queue?id=abc-123'), '/kj/queue?id=:id')
  assert.equal(sanitizeDisplayUrl('http://localhost:3000/verify-email?token=secret123'), '/verify-email?token=:token')
  assert.equal(sanitizeDisplayUrl('http://localhost:3000/book/neon-lounge'), '/book/neon-lounge')
  assert.equal(sanitizeDisplayUrl('http://localhost:3000/no-such-page-abcdef12'), '/no-such-page')
})

test('renderWalkthroughHtml escapes special characters and enforces image priority attributes', () => {
  const sampleReport = {
    vignette: 'queue-lifecycle',
    baseUrl: 'http://localhost:3000',
    startedAt: '2026-12-02T12:00:00Z',
    finishedAt: '2026-12-02T12:01:00Z',
    summary: { beats: 2, findingsTotal: 1, high: 0, medium: 1, info: 0 },
    findings: [{ severity: 'medium', beat: 2, actor: 'host', category: 'layout.overflow', message: 'Overflow <tag>' }],
    beats: [
      {
        index: 1,
        slug: 'show-created',
        title: 'Trent launches <show> & "night"',
        notes: 'Opening <script>note</script>',
        shots: [
          {
            actorId: 'host',
            label: 'Trent · Host Desk',
            role: 'host',
            authenticated: true,
            url: '/kj/queue?id=:id',
            width: 1440,
            height: 900,
            file: 'shots/queue-lifecycle/01-host.webp',
          },
        ],
      },
      {
        index: 2,
        slug: 'singers-joined',
        title: 'Alice joins',
        notes: 'Second step',
        shots: [
          {
            actorId: 'alice',
            label: 'Alice · Phone',
            role: 'mobile',
            authenticated: false,
            url: '/e/NEON123',
            width: 390,
            height: 844,
            file: 'shots/queue-lifecycle/02-alice.webp',
          },
        ],
      },
    ],
  }
  const meta = {
    title: 'Running a Live Karaoke Night',
    category: 'Host Operations',
    summary: 'Walkthrough summary',
    cast: [{ name: 'Trent', role: 'Host (KJ)', description: 'Runs the night' }],
  }

  const docsHtml = renderWalkthroughHtml(sampleReport, {
    mode: 'docs',
    meta,
    nav: { prev: { slug: 'doors-open', title: 'Opening Night' }, next: null },
  })
  assert.match(docsHtml, /Step 1/)
  assert.match(docsHtml, /Trent \(Host \(KJ\)\)/)
  assert.match(docsHtml, /Trent launches &lt;show&gt; &amp; &quot;night&quot;/)
  assert.doesNotMatch(docsHtml, /<script>note<\/script>/)
  assert.doesNotMatch(docsHtml, /localhost:3000/)
  assert.doesNotMatch(docsHtml, /Test Diagnostics|Automated Findings/)
  assert.match(docsHtml, /01-host\.webp"[^>]*width="1440" height="900" fetchpriority="high"/)
  assert.doesNotMatch(docsHtml, /01-host\.webp"[^>]*loading="lazy"/)
  assert.match(docsHtml, /02-alice\.webp"[^>]*width="390" height="844" loading="lazy"/)
  assert.doesNotMatch(docsHtml, /02-alice\.webp"[^>]*fetchpriority=/)
  assert.match(docsHtml, /href="\.\/doors-open\.html"/)

  const testHtml = renderWalkthroughHtml(sampleReport, { mode: 'test', meta })
  assert.match(testHtml, /<details class="qa-report" open>/)
  assert.match(testHtml, /localhost:3000/)
  assert.match(testHtml, /Overflow &lt;tag&gt;/)
})

test('renderWalkthroughIndexHtml groups entries, sets image priority, and uses descriptive links', () => {
  const html = renderWalkthroughIndexHtml([
    {
      slug: 'doors-open',
      title: 'Opening Night',
      category: 'Getting Started',
      order: 2,
      summary: 'Publish and launch',
      cast: [{ name: 'Trent' }, { name: 'Alice' }],
      stepCount: 10,
      previewImage: 'shots/doors-open/01.webp',
      previewWidth: 1440,
      previewHeight: 900,
    },
    {
      slug: 'queue-lifecycle',
      title: 'Running a Live Karaoke Night',
      category: 'Host Operations',
      order: 3,
      summary: 'Live queue',
      cast: [{ name: 'Trent' }, { name: 'Bob' }],
      stepCount: 13,
      previewImage: 'shots/queue-lifecycle/02.webp',
      previewWidth: 390,
      previewHeight: 844,
    },
  ])
  assert.match(html, /Getting Started/)
  assert.match(html, /Host Operations/)
  assert.match(html, /href="\.\/doors-open\.html">Read Walkthrough<span class="sr-only">: Opening Night<\/span>/)
  assert.match(html, /href="\.\/queue-lifecycle\.html">Read Walkthrough<span class="sr-only">: Running a Live Karaoke Night<\/span>/)
  assert.match(html, /01\.webp"[^>]*width="1440" height="900" fetchpriority="high"/)
  assert.doesNotMatch(html, /01\.webp"[^>]*loading="lazy"/)
  assert.match(html, /02\.webp"[^>]*width="390" height="844" loading="lazy"/)
  assert.doesNotMatch(html, /02\.webp"[^>]*fetchpriority=/)
})

test('publishWalkthrough records screenshots and the manifest; the build-time generator renders the Help Center from them', async (t) => {
  const tmpRoot = await fs.mkdtemp(path.join(os.tmpdir(), 'micup-publish-test-'))
  t.after(async () => {
    await fs.rm(tmpRoot, { recursive: true, force: true })
  })
  const outDir = path.join(tmpRoot, 'out')
  const docsHelpDir = path.join(tmpRoot, 'docs-help')
  await fs.mkdir(path.join(outDir, 'shots'), { recursive: true })
  const tinyPng = Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
    'base64'
  )
  await fs.writeFile(path.join(outDir, 'shots', '01-step-mobile.png'), tinyPng)
  await fs.writeFile(path.join(outDir, 'shots', '02-step-host.png'), tinyPng)

  const reportA = {
    vignette: 'alpha-guide',
    baseUrl: 'http://localhost:3000',
    beats: [
      {
        index: 1,
        slug: 'step-one',
        title: 'First step',
        notes: 'Notes',
        shots: [
          {
            actorId: 'alice',
            label: 'Alice',
            role: 'mobile',
            authenticated: false,
            url: 'http://localhost:3000/e/NEON123',
            width: 390,
            height: 844,
            file: 'shots/01-step-mobile.png',
          },
          {
            actorId: 'host',
            label: 'Trent',
            role: 'host',
            authenticated: true,
            url: 'http://localhost:3000/kj/queue?id=123',
            width: 1440,
            height: 900,
            file: 'shots/02-step-host.png',
          },
        ],
      },
    ],
  }
  const reportB = {
    vignette: 'beta-guide',
    baseUrl: 'http://localhost:3000',
    beats: [
      {
        index: 1,
        slug: 'step-two',
        title: 'Second step',
        notes: 'Notes',
        shots: [
          {
            actorId: 'host',
            label: 'Trent',
            role: 'host',
            authenticated: true,
            url: 'http://localhost:3000/kj/songbooks',
            width: 1440,
            height: 900,
            file: 'shots/02-step-host.png',
          },
        ],
      },
    ],
  }

  publishWalkthrough({
    report: reportB,
    outDir,
    docsHelpDir,
    vignetteMeta: { title: 'Beta', category: 'Custom Category', order: 2, summary: 'B', cast: [] },
  })
  publishWalkthrough({
    report: reportA,
    outDir,
    docsHelpDir,
    vignetteMeta: { title: 'Alpha', category: 'Getting Started', order: 1, summary: 'A', cast: [] },
  })
  const entries = refreshPublishedManifest({ docsHelpDir })
  assert.deepEqual(entries.map((e) => e.slug), ['alpha-guide', 'beta-guide'])
  assert.match(entries[0].previewImage, /02-step-host/, 'Landscape host shot is preferred over mobile shot for card preview')
  assert.deepEqual(
    (await fs.readdir(docsHelpDir)).sort(),
    ['manifest.json', 'shots'],
    'publishing writes only manifest.json and shots/; HTML and sitemap.xml come from the web build'
  )

  const files = renderHelpCenterFiles(entries)
  const alphaHtml = files.get('docs/help/alpha-guide.html')
  assert.match(alphaHtml, /href="\.\/beta-guide\.html"/)
  assert.match(alphaHtml, /href="\.\/alpha-guide\.html" aria-current="page"/)
  const quickstartHtml = files.get('docs/help/quickstart.html')
  assert.match(quickstartHtml, /href="\.\/quickstart\.html" aria-current="page"/)
  const devApiHtml = files.get('docs/help/developer-api.html')
  assert.match(devApiHtml, /\/api\/v1\/events\/\{id\}\/requests/)
  assert.match(files.get('sitemap.xml'), /docs\/help\/beta-guide\.html/)
})
