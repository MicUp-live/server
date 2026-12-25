import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const root = path.join(path.dirname(fileURLToPath(import.meta.url)), '..')
const read = (file) => fs.readFileSync(path.join(root, file), 'utf8')
const cloudfront = read('infra/cloudfront.tf')

// Rebuilds a `name = join("; ", [...])` CSP local from infra/cloudfront.tf.
function cspLocal(name) {
  const block = cloudfront.match(new RegExp(`${name} = join\\("; ", \\[([\\s\\S]*?)\\]\\)`))
  assert.ok(block, `${name} not found`)
  const common = cloudfront.match(/csp_common = "([^"]+)"/)[1]
  const swaggerSource = cloudfront.match(/swagger_ui_source = "([^"]+)"/)[1]
  return block[1]
    .split('\n')
    .map((line) => line.trim().replace(/,$/, ''))
    .filter(Boolean)
    .map((item) => (item === 'local.csp_common' ? common : JSON.parse(item)))
    .map((item) => item.replace('${local.swagger_ui_source}', swaggerSource))
    .join('; ')
}

function directives(csp) {
  return new Map(csp.split(';').map((part) => {
    const [name, ...sources] = part.trim().split(/\s+/)
    return [name, sources]
  }))
}

const site = directives(cspLocal('site_csp'))
const swagger = directives(cspLocal('swagger_csp'))
const swaggerSource = cloudfront.match(/swagger_ui_source = "([^"]+)"/)[1]

test('site CSP allows only same-origin scripts and blocks plugins and framing', () => {
  assert.deepEqual(site.get('script-src'), ["'self'"])
  assert.deepEqual(site.get('default-src'), ["'self'"])
  assert.deepEqual(site.get('object-src'), ["'none'"])
  assert.deepEqual(site.get('base-uri'), ["'self'"])
  assert.deepEqual(site.get('frame-ancestors'), ["'self'"])
  assert.deepEqual(site.get('worker-src'), ["'self'"])
})

test('site CSP lets the browser reach the bucket for presigned uploads and downloads', () => {
  assert.ok(site.get('connect-src').includes('https://${aws_s3_bucket.app.bucket_regional_domain_name}'))
})

test('no CSP allows eval or inline scripts', () => {
  for (const policy of [site, swagger]) {
    for (const [name, sources] of policy) {
      assert.ok(!sources.includes("'unsafe-eval'"), `${name} allows eval`)
      if (name.startsWith('script-src')) assert.ok(!sources.includes("'unsafe-inline'"), `${name} allows inline scripts`)
    }
  }
})

test('every cache behavior uses a MicUp response headers policy', () => {
  const behaviors = [...cloudfront.matchAll(/^\s*(?:ordered_cache_behavior|default_cache_behavior)\s*\{/gm)]
  const ids = [...cloudfront.matchAll(/response_headers_policy_id\s*=\s*(\S+)/g)].map((m) => m[1])
  assert.equal(ids.length, 6)
  assert.equal(ids.length, behaviors.length)
  assert.equal(ids.filter((id) => id === 'aws_cloudfront_response_headers_policy.security["swagger"].id').length, 1)
  for (const id of ids) assert.match(id, /^aws_cloudfront_response_headers_policy\.security\["(site|swagger)"\]\.id$/)
  assert.match(cloudfront, /path_pattern\s*=\s*"\/swagger\.html"[\s\S]*?security\["swagger"\]/)
})

test('Swagger UI assets come from the pinned, integrity-checked source the CSP allows', () => {
  assert.deepEqual(swagger.get('script-src'), ["'self'", swaggerSource])
  const html = read('web/public/swagger.html')
  const external = [...html.matchAll(/<(?:script|link)\b[^>]*\b(?:src|href)="(https?:[^"]+)"[^>]*>/g)]
  assert.ok(external.length >= 2)
  for (const [tag, url] of external) {
    assert.ok(url.startsWith(swaggerSource), `${url} is outside ${swaggerSource}`)
    assert.match(tag, /integrity="sha384-/)
  }
})

test('pages and page templates carry no inline scripts or event handlers', () => {
  const files = [
    'web/index.html',
    ...fs.readdirSync(path.join(root, 'web/public')).filter((f) => f.endsWith('.html')).map((f) => `web/public/${f}`),
    'web/scripts/help-center/render.js',
    'web/scripts/help-center/reference-pages.js',
    'web/scripts/prerender-plugin.js',
  ]
  for (const file of files) {
    const text = read(file)
    for (const [tag] of text.matchAll(/<script\b[^>]*>/g)) {
      assert.ok(/\bsrc=/.test(tag) || /application\/ld\+json/.test(tag), `${file}: inline script ${tag}`)
    }
    assert.doesNotMatch(text, /<[a-z][^>]*\son[a-z]+=["']/i, `${file}: inline event handler`)
  }
})
