/**
 * Scene: a curious singer finds MicUp, reads up on it, makes an account, looks
 * around their profile, decides to try hosting, and later forgets their password.
 *
 * User stories
 * - As a visitor, I want the landing page to tell me how to join a show so that I can get in fast.
 * - As a visitor, I want to read why MicUp exists and the docs so that I can judge whether it fits my venue.
 * - As a visitor who mistypes a link, I want a clear "page not found" so that I can find my way back.
 * - As a new singer, I want to create an account with a password so that my favorites follow me.
 * - As a new singer, I want to be told to verify my email, and to see when a verification link is bad,
 *   so that I know what to do next.
 * - As a signed-in singer, I want my profile, passkeys and favorites in one menu so that I can manage my account.
 * - As a returning singer, I want to register a passkey so that I can sign in without a password.
 * - As a singer who opens a host page, I want to be offered host mode instead of an error so that I can start hosting.
 * - As a brand-new host, I want an empty songbook library that tells me what to do first, and my developer keys
 *   close at hand, so that I can set up my catalog.
 * - As a signed-out singer who forgot my password, I want to request a reset link and see when a reset link is bad
 *   so that I can get back in.
 *
 * Users: one disposable local account registered through the UI and deleted at the end; no stored credentials.
 * Token-gated success paths (a real verification or reset link) need mail capture and stay manual.
 */
import assert from 'node:assert/strict'
import crypto from 'node:crypto'
import { makeCast } from '../lib/cast.mjs'
import { blockNonLocalRequests, cleanupTemporaryAccount } from './account-privacy.mjs'

export const name = 'first-visit-and-account'
export const description =
  'Landing, Why MicUp, Docs and 404 for a visitor; registration, email verification states, profile menu, passkeys, favorites, the host-mode gate, empty songbook library and developer keys for a new account; forgot and reset password.'
export const meta = {
  title: 'First Visit, Account Setup, Passkeys & Password Recovery',
  category: 'Getting Started',
  order: 1,
  audience: 'New Singers & Hosts',
  docsSection: 'quickstart',
  summary:
    'Follow Bob as a first-time visitor exploring MicUp, and Alice as she creates an account, registers a passkey, switches into Host Mode, and checks password recovery.',
  cast: makeCast([
    { key: 'alice', role: 'New Account (Desktop)', description: 'Creates a singer account, adds a passkey, and turns on Host Mode.' },
    { key: 'bob', role: 'Visitor (Phone)', description: 'Explores the landing page, docs, and password reset flow while signed out.' },
  ]),
}

async function openProfileItem(actor, itemId) {
  const { page } = actor
  await page.locator('#btn-profile-avatar').click()
  const item = page.locator(`#${itemId}`)
  await item.waitFor({ state: 'visible', timeout: 5000 })
  await item.click()
}

async function closeDialog(page, titleId) {
  const dialog = page.locator(`[aria-labelledby="${titleId}"]`)
  await dialog.getByRole('button', { name: /^(Close|✕)/ }).first().click()
  await dialog.waitFor({ state: 'hidden', timeout: 5000 })
}

async function registerPasskey(runner, actor) {
  const { page, context } = actor
  const authenticator = await context.newCDPSession(page)
  try {
    await authenticator.send('WebAuthn.enable')
    await authenticator.send('WebAuthn.addVirtualAuthenticator', {
      options: {
        protocol: 'ctap2',
        transport: 'internal',
        hasResidentKey: true,
        hasUserVerification: true,
        isUserVerified: true,
        automaticPresenceSimulation: true,
      },
    })
    const dialog = page.getByRole('dialog', { name: /Passkeys/ })
    await dialog.getByRole('button', { name: 'Add Passkey for This Device' }).click()
    await dialog.getByPlaceholder('Device or key name').fill("Alice's Laptop")
    const registration = page.waitForResponse((res) =>
      new URL(res.url()).pathname.endsWith('/api/v1/auth/passkey/register-verify') && res.request().method() === 'POST'
    )
    await dialog.getByRole('button', { name: 'Register Passkey' }).click()
    const result = await registration
    assert.ok(result.ok(), `Passkey registration succeeds (${result.status()})`)
    await dialog.getByText("Alice's Laptop", { exact: true }).waitFor()

    await closeDialog(page, 'passkey-modal-title')
    await openProfileItem(actor, 'btn-profile-passkeys')
    await dialog.getByText("Alice's Laptop", { exact: true }).waitFor()
    await runner.snap(
      'passkey-registered',
      'Alice saves a passkey on her device',
      'Her browser creates a passkey and the saved device name appears when reopening Passkeys & Biometrics.',
      [actor.id]
    )
  } finally {
    await authenticator.detach()
  }
}

export async function run(runner) {
  const target = new URL(runner.baseUrl)
  if (target.protocol !== 'http:' || !['localhost', '127.0.0.1', '[::1]'].includes(target.hostname)) {
    throw new Error('first-visit-and-account registers a disposable account and runs only against a local stack')
  }

  const visitor = await runner.addActor('visitor', { label: 'Bob · Visitor Phone', role: 'mobile' })
  const newcomer = await runner.addActor('newcomer', { label: 'Alice · Desktop', role: 'host' })
  const blockedOrigins = new Set()
  await blockNonLocalRequests(visitor.context, blockedOrigins)
  await blockNonLocalRequests(newcomer.context, blockedOrigins)

  const tag = crypto.randomBytes(6).toString('hex')
  const shortTag = tag.slice(0, 4)
  const email = `alice+demo-${shortTag}@example.test`
  const password = `MicUp!${crypto.randomBytes(16).toString('base64url')}`
  let created = false

  try {
    // 1. Visitor lands, reads Why MicUp and the docs, and mistypes a link
    await visitor.page.goto('/', { waitUntil: 'domcontentloaded' })
    await visitor.page.getByTestId('home-entry-card').waitFor()
    await newcomer.page.goto('/', { waitUntil: 'domcontentloaded' })
    await newcomer.page.getByTestId('home-entry-card').waitFor()
    await runner.snap(
      'landing',
      'Bob and Alice open the MicUp home page',
      'Both phone and desktop views center on a single show-code box so singers can jump straight into a songbook.',
      ['visitor', 'newcomer']
    )

    await newcomer.page.goto('/why', { waitUntil: 'domcontentloaded' })
    await newcomer.page.locator('#why-title').waitFor()
    await visitor.page.goto('/docs/singers', { waitUntil: 'domcontentloaded' })
    await visitor.page.waitForURL(/\/docs\/help\/singers\.html/, { timeout: 10000 })
    await visitor.page.getByRole('heading', { name: /Singer Experience/ }).first().waitFor()
    await runner.snap(
      'why-and-docs',
      'Reading Why MicUp and the singer documentation',
      'Alice reads the Why MicUp overview on desktop while Bob opens the Singer Experience guide on mobile.',
      ['newcomer', 'visitor']
    )

    await visitor.page.goto('/docs', { waitUntil: 'domcontentloaded' })
    await visitor.page.waitForURL(/\/docs\/help\/index\.html/, { timeout: 10000 })
    await visitor.page.getByRole('heading', { name: /MicUp\.live Help Center/ }).first().waitFor()
    await newcomer.page.goto(`/no-such-page-${tag}`, { waitUntil: 'domcontentloaded' })
    await newcomer.page.getByRole('heading', { name: 'Page Not Found' }).waitFor()
    await runner.snap(
      'docs-home-and-not-found',
      'Help Center home and handling a mistyped link',
      'Opening /docs opens the multi-page Help Center hub; visiting an unknown route displays a friendly Page Not Found screen with a button back home.',
      ['visitor', 'newcomer']
    )

    // 2. Newcomer creates a singer account and sees the verification states
    await newcomer.page.goto('/login?mode=register', { waitUntil: 'domcontentloaded' })
    await newcomer.page.locator('#display-name').fill('Alice')
    await newcomer.page.locator('#email').fill(email)
    await newcomer.page.locator('#password').fill(password)
    await runner.snap(
      'register-form',
      'Alice fills out the account registration form',
      'She enters her display name, email, and password (with passkey signup available on supported browsers).',
      ['newcomer']
    )
    const registration = newcomer.page.waitForResponse(
      (res) => res.url().endsWith('/api/v1/auth/register') && res.request().method() === 'POST'
    )
    await newcomer.page.getByRole('button', { name: 'Create Account with Password' }).click()
    const registered = await registration
    assert.equal(registered.status(), 201, 'Registration succeeds')
    created = true
    newcomer.authenticated = true
    await newcomer.page.waitForFunction(() => !window.location.pathname.startsWith('/login'), null, { timeout: 15000 })

    await newcomer.page.goto('/verify-email', { waitUntil: 'domcontentloaded' })
    await newcomer.page.locator('#btn-profile-avatar').waitFor()
    await newcomer.page.waitForTimeout(500)
    await runner.snap(
      'verify-email-prompt',
      'Alice sees the email verification prompt',
      'After registering, /verify-email reminds her to check her inbox and offers a one-click resend button.',
      ['newcomer']
    )

    const clearVerify = runner.expectFailure({
      actor: 'newcomer', method: 'POST', status: 400, url: /\/auth\/verify-email\/confirm$/, alert: /invalid|expired/i,
    })
    await newcomer.page.goto(`/verify-email?token=not-a-real-token-${tag}`, { waitUntil: 'domcontentloaded' })
    await newcomer.page.getByText(/invalid|expired/i).first().waitFor({ timeout: 10000 })
    await runner.snap(
      'verify-email-bad-link',
      'Expired or invalid verification links explain what to do next',
      'Opening an invalid verification link shows a clear error message and an option to request a fresh link.',
      ['newcomer']
    )
    clearVerify()

    // 3. Signed-in singer: profile menu, profile, passkeys, favorites
    await newcomer.page.goto('/', { waitUntil: 'domcontentloaded' })
    await newcomer.page.locator('#btn-profile-avatar').click()
    await newcomer.page.locator('#btn-profile-edit').waitFor()
    await runner.snap(
      'profile-menu',
      'Alice opens her account menu',
      'From the top-right avatar menu, Alice can switch to Host Mode, edit her profile, manage passkeys, or sign out.',
      ['newcomer']
    )
    await newcomer.page.keyboard.press('Escape')
    await newcomer.page.waitForTimeout(200)

    await openProfileItem(newcomer, 'btn-profile-edit')
    const profile = newcomer.page.locator('[aria-labelledby="edit-profile-modal-title"]')
    await profile.waitFor()
    await runner.snap(
      'edit-profile',
      'Alice reviews her profile settings',
      'Edit Profile holds her display name, email, JSON data export, and account deletion.',
      ['newcomer']
    )
    await closeDialog(newcomer.page, 'edit-profile-modal-title')

    await openProfileItem(newcomer, 'btn-profile-passkeys')
    await newcomer.page.locator('[aria-labelledby="passkey-modal-title"]').waitFor()
    await newcomer.page.waitForTimeout(400)
    await runner.snap(
      'passkeys',
      'Alice opens Passkeys & Biometrics',
      'Before adding a credential, the passkey dialog offers to register the current device.',
      ['newcomer']
    )
    if (target.hostname === 'localhost' && ['3000', '8080'].includes(target.port)) {
      await registerPasskey(runner, newcomer)
    } else {
      console.log('Passkey registration uses the default local WebAuthn origin, http://localhost:3000.')
    }
    await closeDialog(newcomer.page, 'passkey-modal-title')
    await newcomer.page.goto('/favorites', { waitUntil: 'domcontentloaded' }).catch(() => {})
    await newcomer.page.getByText('Your repertoire is empty').waitFor({ timeout: 10000 })
    await runner.snap(
      'favorites-empty',
      'Alice visits Favorites before starring any songs',
      'An empty Favorites page gives a clear prompt guiding singers back to a songbook.',
      ['newcomer']
    )

    // 4. Singer tries a host page, switches to host mode, sees an empty library and developer keys
    await newcomer.page.goto('/kj/songbooks', { waitUntil: 'domcontentloaded' })
    await newcomer.page.getByRole('heading', { name: 'Host Mode Not Enabled' }).waitFor()
    await runner.snap(
      'host-mode-gate',
      'Enabling Host Mode from a singer account',
      'Opening a KJ page as a singer offers a one-click Switch to Host Mode prompt instead of a dead end.',
      ['newcomer']
    )
    await newcomer.page.getByRole('button', { name: /Switch to Host Mode Now/ }).click()
    await newcomer.page.getByText(/No songbooks yet/).waitFor({ timeout: 15000 })
    await runner.snap(
      'songbooks-empty',
      'A new host starts with an empty songbook library',
      'Switching to Host Mode opens Your Songbooks with a quick form to create the first catalog.',
      ['newcomer']
    )

    await openProfileItem(newcomer, 'btn-profile-developer-keys')
    await newcomer.page.locator('[aria-labelledby="developer-keys-modal-title"]').waitFor()
    await runner.snap(
      'developer-keys',
      'Opening Developer API Keys as a host',
      'Hosts can generate scoped personal access tokens here for desktop players and custom integrations.',
      ['newcomer']
    )
    await closeDialog(newcomer.page, 'developer-keys-modal-title')

    // 5. Signed out on the phone: a host link redirects to sign in, then forgot password and a bad reset link
    await visitor.page.goto('/kj/queue', { waitUntil: 'domcontentloaded' })
    await visitor.page.waitForURL(/\/login\?returnTo=/, { timeout: 10000 })
    await visitor.page.locator('input[type="email"]').waitFor()
    await runner.snap(
      'signed-out-host-redirect',
      'Signed-out host links redirect to Sign In',
      'Opening /kj/queue while signed out sends Bob to Sign In and preserves the destination return path.',
      ['visitor']
    )

    await visitor.page.goto('/login', { waitUntil: 'domcontentloaded' })
    await visitor.page.getByRole('button', { name: 'Forgot password?' }).click()
    await visitor.page.locator('#email').fill(email)
    const forgot = visitor.page.waitForResponse(
      (res) => res.url().endsWith('/api/v1/auth/forgot-password') && res.request().method() === 'POST'
    )
    await visitor.page.getByRole('button', { name: 'Send Password Reset Link' }).click()
    assert.ok((await forgot).ok(), 'Forgot-password request is accepted')
    await visitor.page.getByText(/reset link|check your inbox/i).first().waitFor()
    await runner.snap(
      'forgot-password-sent',
      'Requesting a password reset link',
      'Submitting an email on Forgot Password displays confirmation to check the inbox.',
      ['visitor']
    )

    const clearReset = runner.expectFailure({
      actor: 'visitor', method: 'POST', status: 400, url: /\/auth\/reset-password$/, alert: /invalid|expired/i,
    })
    await visitor.page.goto('/reset-password', { waitUntil: 'domcontentloaded' })
    await visitor.page.locator('#reset-token').fill(`not-a-real-token-${tag}`)
    assert.ok(await visitor.page.locator('#reset-token').isVisible(), 'The pasted-token field stays visible while typing')
    const newPassword = `MicUp!${crypto.randomBytes(12).toString('base64url')}`
    const pwInputs = visitor.page.locator('input[type="password"]')
    await pwInputs.nth(0).fill(newPassword)
    await pwInputs.nth(1).fill(newPassword)
    const resetResp = visitor.page.waitForResponse(
      (res) => res.url().endsWith('/api/v1/auth/reset-password') && res.request().method() === 'POST'
    )
    await visitor.page.locator('form button[type="submit"]').click()
    assert.equal((await resetResp).status(), 400, 'A fake reset token is rejected')
    await visitor.page.getByText(/invalid|expired/i).first().waitFor()
    await runner.snap(
      'reset-password-bad-link',
      'Invalid password reset tokens are rejected clearly',
      'Entering an expired or invalid reset token displays a clear error without losing the form.',
      ['visitor']
    )
    clearReset()

    // 6. Done exploring: the disposable account is deleted while still signed in
    const cleanup = await cleanupTemporaryAccount(newcomer.page, '')
    assert.ok(cleanup.ok, `Disposable account deletion succeeds (${cleanup.status})`)
    created = false
    newcomer.authenticated = false
  } finally {
    if (created) {
      const cleanup = await cleanupTemporaryAccount(newcomer.page, '').catch((err) => ({ ok: false, status: err.message }))
      if (!cleanup.ok) {
        runner.recordFinding({
          severity: 'high',
          category: 'cleanup.account',
          actor: 'newcomer',
          message: `Disposable account cleanup failed (${cleanup.status}); remove ${email} from the local database`,
        })
      }
    }
    if (blockedOrigins.size) throw new Error(`first-visit-and-account blocked non-local requests: ${[...blockedOrigins].join(', ')}`)
  }
}
