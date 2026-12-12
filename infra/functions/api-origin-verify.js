import cf from 'cloudfront'

// Viewer-request function on /api/*. Copies the origin secret from the
// KeyValueStore into X-Origin-Verify so the API trusts CloudFront-Viewer-Address
// only on requests that came through this distribution. The value is seeded
// out of band (mise run secrets:push-origin-verify), never by OpenTofu.
const kvs = cf.kvs()

// A missing key means the store is not seeded yet: the API then treats the
// request as unverified (report mode) or rejects it (enforce mode).
async function originSecret() {
  try {
    return await kvs.get('origin-verify')
  } catch (err) {
    return ''
  }
}

async function handler(event) {
  const request = event.request
  delete request.headers['x-origin-verify']
  const secret = await originSecret()
  if (secret) {
    request.headers['x-origin-verify'] = { value: secret }
  }
  return request
}
