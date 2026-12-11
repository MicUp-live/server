import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import vm from 'node:vm'
import { fileURLToPath } from 'node:url'

const source = fs.readFileSync(path.join(path.dirname(fileURLToPath(import.meta.url)), 'spa-rewrite.js'), 'utf8')
const sandbox = {}
vm.runInNewContext(source, sandbox)
const { handler } = sandbox

function run(uri, { host = 'micup.live', qs = {} } = {}) {
  const request = { method: 'GET', uri, querystring: qs, headers: host ? { host: { value: host } } : {} }
  return handler({ request })
}

function redirectOf(response) {
  assert.equal(response.statusCode, 301)
  assert.equal(response.statusDescription, 'Moved Permanently')
  return response.headers.location.value
}

test('www redirects to the apex, preserving path and query', () => {
  assert.equal(redirectOf(run('/foo', { host: 'www.micup.live', qs: { a: { value: '1' } } })), 'https://micup.live/foo?a=1')
  assert.equal(redirectOf(run('/', { host: 'www.micup.live' })), 'https://micup.live/')
  assert.equal(redirectOf(run('/why', { host: 'WWW.MicUp.live' })), 'https://micup.live/why')
  assert.equal(
    redirectOf(run('/x', { host: 'www.micup.live', qs: { t: { value: 'a', multiValue: [{ value: 'a' }, { value: 'b' }] }, f: { value: '' } } })),
    'https://micup.live/x?t=a&t=b&f',
  )
})

test('www and alias paths collapse into a single redirect', () => {
  assert.equal(redirectOf(run('/index.html', { host: 'www.micup.live' })), 'https://micup.live/')
  assert.equal(redirectOf(run('/docs', { host: 'www.micup.live' })), 'https://micup.live/docs/help/')
})

test('/index.html redirects to /', () => {
  assert.equal(redirectOf(run('/index.html')), 'https://micup.live/')
  assert.equal(redirectOf(run('/index.html', { qs: { a: { value: '1' } } })), 'https://micup.live/?a=1')
})

test('/docs aliases redirect to the canonical Help Center root', () => {
  for (const uri of ['/docs', '/docs/', '/docs/help', '/docs/help/index.html']) {
    assert.equal(redirectOf(run(uri)), 'https://micup.live/docs/help/', uri)
  }
})

test('/docs/help/ is served from index.html without a redirect', () => {
  assert.equal(run('/docs/help/').uri, '/docs/help/index.html')
})

test('help pages, assets and files pass through untouched', () => {
  for (const uri of ['/docs/help/faq.html', '/assets/app.js', '/robots.txt', '/sitemap.xml', '/og-image.png', '/swagger.html', '/favicon.svg']) {
    assert.equal(run(uri).uri, uri, uri)
  }
})

test('/ and /why are served from their prerendered pages without a redirect', () => {
  assert.equal(run('/').uri, '/home/index.html')
  assert.equal(run('/why').uri, '/why/index.html')
  assert.equal(run('/why', { qs: { utm: { value: 'x' } } }).uri, '/why/index.html')
})

test('/why aliases redirect to the canonical /why', () => {
  for (const uri of ['/why/', '/why/index.html']) {
    assert.equal(redirectOf(run(uri)), 'https://micup.live/why', uri)
  }
  assert.equal(redirectOf(run('/why/', { qs: { a: { value: '1' } } })), 'https://micup.live/why?a=1')
  assert.equal(redirectOf(run('/why/', { host: 'www.micup.live' })), 'https://micup.live/why')
  assert.equal(redirectOf(run('/why/index.html', { host: 'www.micup.live' })), 'https://micup.live/why')
})

test('the prerendered home file is an alias of /', () => {
  assert.equal(redirectOf(run('/home/index.html')), 'https://micup.live/')
  assert.equal(redirectOf(run('/home/index.html', { host: 'www.micup.live' })), 'https://micup.live/')
})

test('extensionless client routes rewrite to the SPA shell', () => {
  for (const uri of ['/home', '/home/', '/whyever', '/why/more', '/e/ABC123', '/book/my-book', '/kj/queue/123', '/docs/faq', '/no/such/page']) {
    assert.equal(run(uri).uri, '/index.html', uri)
  }
})

test('dots in a parent segment do not defeat the SPA fallback', () => {
  assert.equal(run('/v1.2/page').uri, '/index.html')
})

test('/api is never rewritten or redirected', () => {
  assert.equal(run('/api/v1/healthz').uri, '/api/v1/healthz')
  assert.equal(run('/api/v1/healthz', { host: 'www.micup.live' }).uri, '/api/v1/healthz')
})

test('a missing Host header redirects relatively', () => {
  assert.equal(redirectOf(run('/index.html', { host: '' })), '/')
})
