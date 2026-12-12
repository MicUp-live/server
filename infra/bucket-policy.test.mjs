import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import vm from 'node:vm'
import { fileURLToPath } from 'node:url'

const infraDir = path.dirname(fileURLToPath(import.meta.url))
const s3tf = fs.readFileSync(path.join(infraDir, 's3.tf'), 'utf8')

function statementBlock(sid) {
  const sidAt = /Sid\s*=\s*"/g
  const found = [...s3tf.matchAll(sidAt)]
  const index = found.findIndex((m) => s3tf.startsWith(`${sid}"`, m.index + m[0].length))
  assert.notEqual(index, -1, `statement ${sid} missing from infra/s3.tf`)
  const start = found[index].index
  const end = index + 1 < found.length ? found[index + 1].index : undefined
  return s3tf.slice(start, end)
}

function deniedResources() {
  const block = statementBlock('DenyCloudFrontPrivatePrefix')
  assert.match(block, /Effect\s*=\s*"Deny"/)
  assert.match(block, /Service\s*=\s*"cloudfront\.amazonaws\.com"/)
  assert.match(block, /Action\s*=\s*"s3:GetObject"/)
  return [...block.matchAll(/"\$\{aws_s3_bucket\.app\.arn\}\/([^"]+)"/g)].map((m) => m[1])
}

test('CloudFront is denied private location assets and raw import manifests', () => {
  const denied = deniedResources()
  assert.ok(denied.includes('private/*'), `deny list ${JSON.stringify(denied)} must include private/*`)
  assert.ok(denied.includes('imports/*'), `deny list ${JSON.stringify(denied)} must include imports/*`)
})

test('the viewer-request function forwards dotted import keys to S3, so only the bucket policy protects them', () => {
  const sandbox = {}
  vm.runInNewContext(fs.readFileSync(path.join(infraDir, 'functions', 'spa-rewrite.js'), 'utf8'), sandbox)
  const request = { method: 'GET', uri: '/imports/0b6f6c7e-1111-4222-8333-944445555666.json', querystring: {}, headers: { host: { value: 'micup.live' } } }
  assert.equal(sandbox.handler({ request }).uri, request.uri)
})
