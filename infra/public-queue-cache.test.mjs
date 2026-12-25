import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const infraDir = path.dirname(fileURLToPath(import.meta.url))
const cfTf = fs.readFileSync(path.join(infraDir, 'cloudfront.tf'), 'utf8')

function resourceBlock(type, name) {
  const re = new RegExp(`resource\\s+"${type}"\\s+"${name}"\\s*\\{`)
  const match = cfTf.match(re)
  assert.ok(match, `missing resource ${type}.${name} in infra/cloudfront.tf`)
  let depth = 0
  let i = match.index + match[0].length - 1
  for (; i < cfTf.length; i++) {
    if (cfTf[i] === '{') depth++
    else if (cfTf[i] === '}') {
      depth--
      if (depth === 0) return cfTf.slice(match.index, i + 1)
    }
  }
  assert.fail(`unterminated resource ${type}.${name}`)
}

test('CloudFront evaluates /api/v1/events/*/queue before /api/* with origin verification', () => {
  const queueMatch = cfTf.match(/path_pattern\s*=\s*"\/api\/v1\/events\/\*\/queue"/)
  const apiMatch = cfTf.match(/path_pattern\s*=\s*"\/api\/\*"/)
  assert.ok(queueMatch, 'missing /api/v1/events/*/queue behavior')
  assert.ok(apiMatch, 'missing /api/* behavior')
  assert.ok(queueMatch.index < apiMatch.index, '/api/v1/events/*/queue must precede /api/* in ordered_cache_behavior')

  const behaviorSlice = cfTf.slice(queueMatch.index, apiMatch.index)
  assert.match(behaviorSlice, /cache_policy_id\s*=\s*aws_cloudfront_cache_policy\.public_queue\.id/)
  assert.match(behaviorSlice, /origin_request_policy_id\s*=\s*aws_cloudfront_origin_request_policy\.public_queue\.id/)
  assert.match(behaviorSlice, /function_arn\s*=\s*aws_cloudfront_function\.api_origin_verify\.arn/)
  assert.match(behaviorSlice, /allowed_methods\s*=\s*\["GET",\s*"HEAD",\s*"OPTIONS"\]/)
  assert.match(behaviorSlice, /cached_methods\s*=\s*\["GET",\s*"HEAD"\]/)
})

test('public_queue cache policy obeys origin Cache-Control and keys only on Origin and since', () => {
  const block = resourceBlock('aws_cloudfront_cache_policy', 'public_queue')
  assert.match(block, /min_ttl\s*=\s*0/)
  assert.match(block, /default_ttl\s*=\s*0/)
  assert.match(block, /cookie_behavior\s*=\s*"none"/)
  assert.match(block, /items\s*=\s*\["Origin"\]/)
  assert.match(block, /items\s*=\s*\["since"\]/)
  assert.doesNotMatch(block, /Authorization/i)
})

test('public_queue origin request policy forwards origin-verify and viewer IP without auth or cookies', () => {
  const block = resourceBlock('aws_cloudfront_origin_request_policy', 'public_queue')
  assert.match(block, /cookie_behavior\s*=\s*"none"/)
  assert.match(block, /query_string_behavior\s*=\s*"none"/)
  assert.match(block, /"X-Origin-Verify"/)
  assert.match(block, /"CloudFront-Viewer-Address"/)
  assert.doesNotMatch(block, /Authorization/i)
})

test('CloudFront disables negative caching for 403 and 5xx origin errors', () => {
  const dist = resourceBlock('aws_cloudfront_distribution', 'site')
  assert.match(dist, /dynamic\s+"custom_error_response"[\s\S]*?error_caching_min_ttl\s*=\s*0/)
  for (const code of ['403', '500', '502', '503', '504']) {
    assert.match(dist, new RegExp(`"${code}"`), `missing error_caching_min_ttl=0 override for HTTP ${code}`)
  }
})
