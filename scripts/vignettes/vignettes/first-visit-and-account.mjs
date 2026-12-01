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
import { blockNonLocalRequests, cleanupTemporaryAccount } from './account-privacy.mjs'

export const name = 'first-visit-and-account'
export const description =
  'Landing, Why MicUp, Docs and 404 for a visitor; registration, email verification states, profile menu, passkeys, favorites, the host-mode gate, empty songbook library and developer keys for a new account; forgot and reset password.'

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
    await dialog.getByPlaceholder('Device or key name').fill('Vignette Passkey')
    const registration = page.waitForResponse((res) =>
      new URL(res.url()).pathname.endsWith('/api/v1/auth/passkey/register-verify') && res.request().method() === 'POST'
    )
    await dialog.getByRole('button', { name: 'Register Passkey' }).click()
    const result = await registration
    assert.ok(result.ok(), `Passkey registration succeeds (${result.status()})`)
    await dialog.getByText('Vignette Passkey', { exact: true }).waitFor()

    await closeDialog(page, 'passkey-modal-title')
    await openProfileItem(actor, 'btn-profile-passkeys')
    await dialog.getByText('Vignette Passkey', { exact: true }).waitFor()
    await runner.snap(
      'passkey-registered',
      'The singer registers a passkey',
      'The browser authenticator creates a passkey and the saved name is visible after reopening the manager.',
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

  const visitor = await runner.addActor('visitor', { label: 'Visitor (Mobile, signed out)', role: 'mobile' })
  const newcomer = await runner.addActor('newcomer', { label: 'New account (Desktop)', role: 'host' })
  const blockedOrigins = new Set()
  await blockNonLocalRequests(visitor.context, blockedOrigins)
  await blockNonLocalRequests(newcomer.context, blockedOrigins)

  const tag = crypto.randomBytes(6).toString('hex')
  const email = `vignette-newcomer-${tag}@example.test`
  const password = `Vignette!${crypto.randomBytes(16).toString('base64url')}`
  let created = false

  try {
    // 1. Visitor lands, reads Why MicUp and the docs, and mistypes a link
    await visitor.page.goto('/', { waitUntil: 'domcontentloaded' })
    await visitor.page.getByTestId('home-entry-card').waitFor()
    await newcomer.page.goto('/', { waitUntil: 'domcontentloaded' })
    await newcomer.page.getByTestId('home-entry-card').waitFor()
    await runner.snap(
      'landing',
      'A visitor lands on MicUp',
      'Phone and desktop landing: one show-code field and the solid Open Songbook action.',
      ['visitor', 'newcomer']
    )

    await newcomer.page.goto('/why', { waitUntil: 'domcontentloaded' })
    await newcomer.page.locator('#why-title').waitFor()
    await visitor.page.goto('/docs/singers', { waitUntil: 'domcontentloaded' })
    await visitor.page.getByRole('heading', { name: /Singer Experience/ }).first().waitFor()
    await visitor.page.waitForFunction(() => {
      const section = document.getElementById('singers')
      return section && Math.abs(section.getBoundingClientRect().top) < 320
    }, null, { timeout: 10000 })
    await runner.snap(
      'why-and-docs',
      'The visitor reads Why MicUp and the singer docs',
      'Desktop: the Why MicUp page. Phone: /docs/singers opens straight to the Singer Experience section.',
      ['newcomer', 'visitor']
    )

    await visitor.page.goto('/docs', { waitUntil: 'domcontentloaded' })
    await visitor.page.getByRole('heading', { name: /Quick Start/ }).first().waitFor()
    await newcomer.page.goto(`/no-such-page-${tag}`, { waitUntil: 'domcontentloaded' })
    await newcomer.page.getByRole('heading', { name: 'Page Not Found' }).waitFor()
    await runner.snap(
      'docs-home-and-not-found',
      'Docs start page, and a mistyped link',
      'Phone: /docs defaults to Quick Start. Desktop: an unknown URL shows Page Not Found with a way home.',
      ['visitor', 'newcomer']
    )

    // 2. Newcomer creates a singer account and sees the verification states
    await newcomer.page.goto('/login?mode=register', { waitUntil: 'domcontentloaded' })
    await newcomer.page.locator('#display-name').fill('Riley Newcomer')
    await newcomer.page.locator('#email').fill(email)
    await newcomer.page.locator('#password').fill(password)
    await runner.snap(
      'register-form',
      'The newcomer fills in the register form',
      'Create Account: name, email and password, with the passkey option when the browser supports it.',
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
      'The new account is asked to verify its email',
      '/verify-email with no link shows the check-your-inbox prompt and a resend action.',
      ['newcomer']
    )

    const clearVerify = runner.expectFailure({
      actor: 'newcomer', method: 'POST', status: 400, url: /\/auth\/verify-email\/confirm$/, alert: /invalid|expired/i,
    })
    await newcomer.page.goto(`/verify-email?token=not-a-real-token-${tag}`, { waitUntil: 'domcontentloaded' })
    await newcomer.page.getByText(/invalid|expired/i).first().waitFor({ timeout: 10000 })
    await runner.snap(
      'verify-email-bad-link',
      'A broken verification link explains itself',
      'An invalid token shows the error state and a way to send a fresh link. The 400 is provoked on purpose.',
      ['newcomer']
    )
    clearVerify()

    // 3. Signed-in singer: profile menu, profile, passkeys, favorites
    await newcomer.page.goto('/', { waitUntil: 'domcontentloaded' })
    await newcomer.page.locator('#btn-profile-avatar').click()
    await newcomer.page.locator('#btn-profile-edit').waitFor()
    await runner.snap(
      'profile-menu',
      'The singer opens the profile menu',
      'Account menu: switch to host mode, profile, passkeys, and sign out.',
      ['newcomer']
    )
    await newcomer.page.keyboard.press('Escape')
    await newcomer.page.waitForTimeout(200)

    await openProfileItem(newcomer, 'btn-profile-edit')
    const profile = newcomer.page.locator('[aria-labelledby="edit-profile-modal-title"]')
    await profile.waitFor()
    await runner.snap(
      'edit-profile',
      'The singer reviews their profile',
      'Edit Profile: screen name, email, data export and account deletion.',
      ['newcomer']
    )
    await closeDialog(newcomer.page, 'edit-profile-modal-title')

    await openProfileItem(newcomer, 'btn-profile-passkeys')
    await newcomer.page.locator('[aria-labelledby="passkey-modal-title"]').waitFor()
    await newcomer.page.waitForTimeout(400)
    await runner.snap(
      'passkeys',
      'The singer opens Passkeys & Biometrics',
      'The passkey manager starts empty and offers to add the first passkey.',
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
      'The singer opens Favorites before saving any songs',
      'The Favorites page empty state points back to a songbook.',
      ['newcomer']
    )

    // 4. Singer tries a host page, switches to host mode, sees an empty library and developer keys
    await newcomer.page.goto('/kj/songbooks', { waitUntil: 'domcontentloaded' })
    await newcomer.page.getByRole('heading', { name: 'Host Mode Not Enabled' }).waitFor()
    await runner.snap(
      'host-mode-gate',
      'A singer opens a host page',
      'The host gate offers Switch to Host Mode instead of an error.',
      ['newcomer']
    )
    await newcomer.page.getByRole('button', { name: /Switch to Host Mode Now/ }).click()
    await newcomer.page.getByText(/No songbooks yet/).waitFor({ timeout: 15000 })
    await runner.snap(
      'songbooks-empty',
      'The new host sees an empty songbook library',
      'Your Songbooks with no books: the create field and the first-step hint.',
      ['newcomer']
    )

    await openProfileItem(newcomer, 'btn-profile-developer-keys')
    await newcomer.page.locator('[aria-labelledby="developer-keys-modal-title"]').waitFor()
    await runner.snap(
      'developer-keys',
      'The host opens Developer API Keys',
      'Hosts get a Developer API Keys dialog for OpenKJ and other integrations; no key is created.',
      ['newcomer']
    )
    await closeDialog(newcomer.page, 'developer-keys-modal-title')

    // 5. Signed out on the phone: a host link redirects to sign in, then forgot password and a bad reset link
    await visitor.page.goto('/kj/queue', { waitUntil: 'domcontentloaded' })
    await visitor.page.waitForURL(/\/login\?returnTo=/, { timeout: 10000 })
    await visitor.page.locator('input[type="email"]').waitFor()
    await runner.snap(
      'signed-out-host-redirect',
      'Signed out, a host page sends you to sign in',
      'Opening /kj/queue signed out redirects to Sign In with a return path.',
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
      'A signed-out singer asks for a password reset',
      'Forgot password: the link is sent and the page says to check the inbox.',
      ['visitor']
    )

    const clearReset = runner.expectFailure({
      actor: 'visitor', method: 'POST', status: 400, url: /\/auth\/reset-password$/, alert: /invalid|expired/i,
    })
    await visitor.page.goto('/reset-password', { waitUntil: 'domcontentloaded' })
    await visitor.page.locator('#reset-token').fill(`not-a-real-token-${tag}`)
    assert.ok(await visitor.page.locator('#reset-token').isVisible(), 'The pasted-token field stays visible while typing')
    const newPassword = `Vignette!${crypto.randomBytes(12).toString('base64url')}`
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
      'A bad reset link is rejected clearly',
      'Set New Password with the pasted token field still showing: a fake token gets "invalid or expired". The 400 is provoked on purpose.',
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
