import fs from 'node:fs'
import path from 'node:path'
import { chromium } from 'playwright-core'
import { renderWalkthroughHtml } from '../../../web/scripts/help-center/render.js'

const CHROME_CANDIDATES = [
  process.env.CHROME_PATH,
  '/usr/bin/google-chrome-stable',
  '/usr/bin/google-chrome',
  '/usr/bin/chromium',
  '/usr/bin/chromium-browser',
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
].filter(Boolean)

export function findChromeExecutable() {
  for (const candidate of CHROME_CANDIDATES) {
    if (fs.existsSync(candidate)) return candidate
  }
  throw new Error(
    'No Chrome/Chromium executable found. Set CHROME_PATH=/path/to/chrome or install google-chrome-stable.'
  )
}

export const VIEWPORTS = {
  host: {
    viewport: { width: 1440, height: 900 },
    deviceScaleFactor: 1,
    isMobile: false,
    hasTouch: false,
  },
  stage: {
    viewport: { width: 1280, height: 720 },
    deviceScaleFactor: 1,
    isMobile: false,
    hasTouch: false,
  },
  mobile: {
    viewport: { width: 390, height: 844 },
    deviceScaleFactor: 2,
    isMobile: true,
    hasTouch: true,
    userAgent:
      'Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36',
  },
}

export function hasFailingFindings(findings) {
  return findings.some(({ severity }) => severity === 'high' || severity === 'medium')
}

/**
 * Wait (max 1.5s) for finite CSS animations/transitions, such as a drawer
 * sliding in, to finish so screenshots never catch a sheet mid-slide.
 * Infinite animations (spinners, pulses) are ignored.
 */
async function settleAnimations(page) {
  try {
    await page.evaluate(() => {
      const finite = document.getAnimations().filter((a) => {
        const t = a.effect?.getComputedTiming?.()
        return a.playState === 'running' && t && Number.isFinite(t.endTime)
      })
      if (finite.length === 0) return null
      return Promise.race([
        Promise.allSettled(finite.map((a) => a.finished)),
        new Promise((resolve) => setTimeout(resolve, 1500)),
      ]).then(() => null)
    })
  } catch {
    // Page navigating or closed; take the screenshot anyway.
  }
}

export class VignetteRunner {
  constructor({ baseUrl, outDir, headed = false, slowMo = 0, vignetteName = 'vignette', vignetteMeta = null }) {
    this.baseUrl = baseUrl.replace(/\/+$/, '')
    this.outDir = outDir
    this.headed = headed
    this.slowMo = slowMo
    this.vignetteName = vignetteName
    this.vignetteMeta = vignetteMeta
    this.browser = null
    this.actors = new Map()
    this.beats = []
    this.findings = []
    this.pendingResponses = new Set()
    this.expectedFailures = []
    this.publicRequestTimestamps = []
    this.startedAt = new Date().toISOString()
    this.beatCounter = 0
  }

  async init() {
    fs.mkdirSync(path.join(this.outDir, 'shots'), { recursive: true })
    const executablePath = findChromeExecutable()
    this.browser = await chromium.launch({
      executablePath,
      headless: !this.headed,
      slowMo: this.slowMo,
      args: ['--disable-dev-shm-usage'],
    })
  }

  async addActor(id, { label, role = 'mobile', authenticated = false, storageStatePath = null } = {}) {
    const preset = VIEWPORTS[role] || VIEWPORTS.mobile
    const contextOptions = {
      ...preset,
      baseURL: this.baseUrl,
      permissions: [],
    }
    if (storageStatePath && fs.existsSync(storageStatePath)) {
      contextOptions.storageState = storageStatePath
    }

    const context = await this.browser.newContext(contextOptions)
    const page = await context.newPage()
    page.setDefaultTimeout(20000)

    const actor = { id, label: label || id, role, authenticated, context, page }
    this.actors.set(id, actor)
    this._attachDiagnostics(actor)
    return actor
  }

  _attachDiagnostics(actor) {
    const { page, id } = actor

    page.on('pageerror', (err) => {
      const msg = err?.message || String(err)
      if (msg.includes('WebSocket') || msg.includes('vite')) return
      this.recordFinding({
        severity: 'high',
        category: 'pageerror',
        actor: id,
        message: msg,
        url: page.url(),
      })
    })

    page.on('console', (msg) => {
      if (msg.type() === 'error') {
        const text = msg.text()
        // Ignore expected unauthenticated session-restore 401 log if emitted by browser
        if (!actor.authenticated && text.includes('401')) return
        // Ignore Vite dev server HMR websocket notifications
        if (text.includes('[vite]') || text.includes('WebSocket') || text.includes('ws://')) return
        if (
          text.includes('Failed to load resource: the server responded with a status of 409') ||
          text.includes('Failed to load resource: the server responded with a status of 429') ||
          text.includes('Failed to load resource: the server responded with a status of 404')
        ) return
        if (actor.expectedOffline && text.includes('net::ERR_INTERNET_DISCONNECTED')) return
        if (this._matchExpectedConsole(id, text)) return
        if (
          text.includes('[MicUp API] POST') &&
          ((text.includes('-> 409') && text.includes('error: max_active_limit')) ||
            (text.includes('-> 429') && text.includes('error: submission_cooldown')))
        ) return
        if (
          text.includes('[MicUp API] GET') &&
          text.includes('/import-jobs/latest -> 404') &&
          text.includes('no import job')
        ) return
        this.recordFinding({
          severity: 'medium',
          category: 'console.error',
          actor: id,
          message: text,
          url: page.url(),
        })
      }
    })

    page.on('response', (res) => {
      try {
        if (
          res.request().method() === 'POST' &&
          /\/events\/[^/]+\/requests$/.test(new URL(res.url()).pathname)
        ) {
          this.publicRequestTimestamps.push(Date.now())
        }
      } catch {}
      const pending = this._inspectResponse(actor, res)
      this.pendingResponses.add(pending)
      pending.finally(() => this.pendingResponses.delete(pending))
    })
  }

  async _inspectResponse(actor, res) {
    const status = res.status()
    if (status < 400) return
    const url = res.url()
    // Guest singers check /auth/me on boot and expect 401
    if (!actor.authenticated && status === 401 && url.includes('/auth/me')) return

    let responseBody = ''
    try {
      responseBody = await res.text()
    } catch {
      // Response body unavailable
    }
    if (this._matchExpectedResponse(actor.id, res.request().method(), status, url)) return
    if (res.request().method() === 'DELETE' && new URL(url).pathname.endsWith('/auth/me')) {
      responseBody = ''
    }
    if (url.includes('/requests') && (status === 409 || status === 429)) {
      try {
        const error = JSON.parse(responseBody).error
        if (
          (status === 409 && error === 'max_active_limit') ||
          (status === 429 && error === 'submission_cooldown')
        ) {
          this.recordFinding({
            severity: 'info',
            category: 'admission.expected_rejection',
            actor: actor.id,
            message: `${res.request().method()} ${url} -> ${status} (${error})`,
            url: actor.page.url(),
          })
          return
        }
      } catch {
        // Non-policy responses remain unexpected failures.
      }
    }
    if (
      status === 404 &&
      res.request().method() === 'GET' &&
      url.includes('/import-jobs/latest') &&
      responseBody.trim() === 'no import job'
    ) {
      this.recordFinding({
        severity: 'info',
        category: 'import.no_prior_job',
        actor: actor.id,
        message: `GET ${url} -> 404 (no import job)`,
        url: actor.page.url(),
      })
      return
    }
    this.recordFinding({
      severity: status >= 500 ? 'high' : 'medium',
      category: `http.${status}`,
      actor: actor.id,
      message: `${res.request().method()} ${url} -> ${status}${responseBody ? ` (${responseBody.slice(0, 200)})` : ''}`,
      url: actor.page.url(),
    })
  }

  /**
   * Declares an HTTP failure a beat provokes on purpose (an invalid token, an
   * unknown URL). Matching responses, the browser/API console errors they cause,
   * and an error banner matching `alert` are not findings; say so in the beat notes.
   * Returns a function that removes the expectation.
   */
  expectFailure({ actor, method = null, status, url, alert = null }) { // status: a code or a list of codes
    const entry = { actor, method: method ? method.toUpperCase() : null, status, url, alert }
    this.expectedFailures.push(entry)
    return () => {
      this.expectedFailures = this.expectedFailures.filter((item) => item !== entry)
    }
  }

  _matchExpectedResponse(actorId, method, status, url) {
    return this.expectedFailures.find((item) =>
      item.actor === actorId &&
      [].concat(item.status).includes(status) &&
      (!item.method || item.method === method) &&
      item.url.test(url)
    )
  }

  _matchExpectedConsole(actorId, text) {
    return this.expectedFailures.some((item) => {
      if (item.actor !== actorId) return false
      const statuses = [].concat(item.status)
      if (statuses.some((code) => text.includes(`the server responded with a status of ${code}`))) return true
      const api = text.match(/^\[MicUp API\] (\w+) (\S+) -> (\d+)/)
      return Boolean(api && statuses.includes(Number(api[3])) &&
        (!item.method || item.method === api[1]) && item.url.test(api[2]))
    })
  }

  recordFinding(finding) {
    const entry = {
      at: new Date().toISOString(),
      beat: this.beatCounter,
      ...finding,
    }
    this.findings.push(entry)
    const icon = entry.severity === 'high' ? '!!' : entry.severity === 'medium' ? '!' : 'i'
    console.log(`  [FINDING ${icon}] (${entry.actor}/${entry.category}): ${entry.message}`)
  }

  async _inspectPageHealth(actor, beatTitle) {
    const { page, id } = actor
    if (page.url() === 'about:blank') return
    try {
      // Mobile contexts (isMobile) widen the layout viewport to fit overflowing
      // content, so compare against the configured device width, not innerWidth.
      const deviceWidth = page.viewportSize?.()?.width || null
      const checks = await page.evaluate((configuredWidth) => {
        const doc = document.documentElement
        const overflowPx = Math.round(doc.scrollWidth - (configuredWidth || window.innerWidth))
        const brokenImages = Array.from(document.images)
          .filter((img) => img.complete && img.naturalWidth === 0)
          .map((img) => img.src)
        const errorBanners = Array.from(
          document.querySelectorAll('[role="alert"], .error-banner, .toast-error')
        )
          .map((el) => el.textContent?.trim())
          .filter(Boolean)
        return { overflowPx, brokenImages, errorBanners, title: document.title }
      }, deviceWidth)

      if (checks.overflowPx > 2) {
        this.recordFinding({
          severity: 'medium',
          category: 'layout.overflow',
          actor: id,
          message: `Horizontal overflow of ${checks.overflowPx}px at "${beatTitle}"`,
          url: page.url(),
        })
      }
      if (checks.brokenImages.length > 0) {
        this.recordFinding({
          severity: 'medium',
          category: 'media.broken_image',
          actor: id,
          message: `Broken image(s): ${checks.brokenImages.join(', ')}`,
          url: page.url(),
        })
      }
      for (const banner of checks.errorBanners) {
        if (this.expectedFailures.some((item) => item.actor === id && item.alert?.test(banner))) continue
        this.recordFinding({
          severity: 'info',
          category: 'ui.alert',
          actor: id,
          message: `Visible alert/error banner at "${beatTitle}": ${banner}`,
          url: page.url(),
        })
      }
    } catch {
      // Ignore if page is navigating
    }
  }

  async snap(slug, title, notes = '', actorIds = null) {
    this.beatCounter += 1
    const num = String(this.beatCounter).padStart(2, '0')
    const targets = actorIds
      ? actorIds.map((id) => this.actors.get(id)).filter(Boolean)
      : Array.from(this.actors.values())

    console.log(`\n[Beat ${num}] ${title}`)
    if (notes) console.log(`  ${notes}`)

    const shots = []
    for (const actor of targets) {
      await this._inspectPageHealth(actor, title)
      const filename = `${num}-${slug}-${actor.id}.png`
      const relPath = path.join('shots', filename)
      const fullPath = path.join(this.outDir, relPath)
      try {
        await settleAnimations(actor.page)
        await actor.page.screenshot({
          path: fullPath,
          fullPage: false,
          animations: 'disabled',
          timeout: 30000,
        })
        const preset = VIEWPORTS[actor.role] || VIEWPORTS.mobile
        shots.push({
          actorId: actor.id,
          label: actor.label,
          role: actor.role,
          authenticated: actor.authenticated,
          url: actor.page.url(),
          width: preset.viewport.width,
          height: preset.viewport.height,
          file: relPath,
        })
      } catch (err) {
        this.recordFinding({
          severity: 'high',
          category: 'screenshot.failed',
          actor: actor.id,
          message: `Screenshot failed at "${title}": ${err.message}`,
          url: actor.page.url(),
        })
      }
    }

    this.beats.push({
      index: this.beatCounter,
      slug,
      title,
      notes,
      at: new Date().toISOString(),
      shots,
    })
  }

  async writeReport() {
    while (this.pendingResponses.size) await Promise.all(this.pendingResponses)
    const report = {
      vignette: this.vignetteName,
      meta: this.vignetteMeta,
      baseUrl: this.baseUrl,
      startedAt: this.startedAt,
      finishedAt: new Date().toISOString(),
      actors: Array.from(this.actors.values()).map(({ id, label, role, authenticated }) => ({
        id,
        label,
        role,
        authenticated,
      })),
      summary: {
        beats: this.beats.length,
        findingsTotal: this.findings.length,
        high: this.findings.filter((f) => f.severity === 'high').length,
        medium: this.findings.filter((f) => f.severity === 'medium').length,
        info: this.findings.filter((f) => f.severity === 'info').length,
      },
      findings: this.findings,
      beats: this.beats,
    }

    const jsonPath = path.join(this.outDir, 'findings.json')
    fs.writeFileSync(jsonPath, JSON.stringify(report, null, 2))

    const htmlPath = path.join(this.outDir, 'storyboard.html')
    fs.writeFileSync(htmlPath, renderWalkthroughHtml(report, { mode: 'test', meta: this.vignetteMeta }))

    return { jsonPath, htmlPath, report }
  }

  async close() {
    if (this.browser) {
      await this.browser.close()
      this.browser = null
    }
  }
}
