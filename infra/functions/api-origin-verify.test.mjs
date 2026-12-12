import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import vm from 'node:vm'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
const source = fs.readFileSync(path.join(here, 'api-origin-verify.js'), 'utf8')

// CloudFront Functions resolve `import cf from 'cloudfront'`; node:vm scripts
// cannot, so the import is swapped for an injected stub.
function load(store) {
  const script = source.replace(/^import cf from 'cloudfront'\n/m, '')
  assert.notEqual(script, source, 'expected the cloudfront import on the first line')
  const sandbox = {
    cf: {
      kvs: () => ({
        get: async (key) => {
          if (!(key in store)) throw new Error('key not found')
          return store[key]
        },
      }),
    },
  }
  vm.runInNewContext(script, sandbox)
  return sandbox.handler
}

function request(headers = {}) {
  return { request: { method: 'GET', uri: '/api/v1/healthz', querystring: {}, headers } }
}

test('adds the origin secret from the KeyValueStore', async () => {
  const handler = load({ 'origin-verify': 'kvs-value' })
  const out = await handler(request())
  assert.equal(out.headers['x-origin-verify'].value, 'kvs-value')
  assert.equal(out.uri, '/api/v1/healthz')
})

test('replaces a client-supplied origin header', async () => {
  const handler = load({ 'origin-verify': 'kvs-value' })
  const out = await handler(request({ 'x-origin-verify': { value: 'forged' } }))
  assert.equal(out.headers['x-origin-verify'].value, 'kvs-value')
})

test('drops a client-supplied origin header when the store is not seeded', async () => {
  const handler = load({})
  const out = await handler(request({ 'x-origin-verify': { value: 'forged' }, accept: { value: '*/*' } }))
  assert.equal(out.headers['x-origin-verify'], undefined)
  assert.equal(out.headers.accept.value, '*/*')
})
