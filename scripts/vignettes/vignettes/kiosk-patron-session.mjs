/**
 * Scene: A venue tablet taking requests from walk-up patrons.
 *
 * User stories
 * - As a patron at the venue tablet, I want to search, request and see that I'm in line so that I don't need my phone.
 * - As the next patron, I want the kiosk reset to a clean search so that I don't see someone else's request.
 * - As a venue, I want an idle kiosk to clear itself after 45 seconds so that abandoned forms don't linger.
 * - As a host, I want a PIN to exit kiosk mode so that patrons can't leave it.
 *
 * Users: the bootstrapped vignette host and an anonymous kiosk; the show is deleted at the end.
 */
import assert from 'node:assert/strict'
import { DEFAULT_VENUE, makeCast } from '../lib/cast.mjs'
import {
  createShowViaUI,
  ensureHostLoggedIn,
  hostDeleteEventViaApi,
} from '../lib/micup.mjs'

export const name = 'kiosk-patron-session'
export const meta = {
  title: 'Venue Tablet Kiosk: Walk-Up Requests, Idle Reset & PIN Exit',
  category: 'Venue Hardware',
  order: 8,
  audience: 'Venues & Hosts',
  docsSection: 'stage-kiosk',
  summary:
    'Walk through Alice submitting a song on a shared venue tablet, the 45-second privacy reset clearing Bob\'s abandoned form, and KJ Trent unlocking the kiosk with the host PIN.',
  cast: makeCast([
    'trent',
    { key: 'alice', role: 'Walk-Up Patron', description: 'Submits a song request on the venue tablet without using a phone.' },
    { key: 'bob', role: 'Walk-Up Patron', description: 'Starts typing a request and walks away, triggering the 45-second idle reset.' },
  ]),
}

export async function run(runner, config) {
  const host = await runner.addActor('host', {
    label: 'Trent · Host Desk',
    role: 'host',
    storageStatePath: config.hostStorageState,
  })
  const kiosk = await runner.addActor('kiosk', { label: 'Venue Tablet Kiosk', role: 'host' })
  let show

  try {
    await ensureHostLoggedIn(host, { email: config.hostEmail, password: config.hostPassword })
    show = await createShowViaUI(host, {
      venueName: DEFAULT_VENUE,
      showTitle: 'Walk-Up Kiosk Night',
      songbookName: config.songbookName,
      autoAccept: true,
      kioskPin: '2468',
    })

    await kiosk.page.goto(`/kiosk/${encodeURIComponent(show.joinCode)}`, { waitUntil: 'domcontentloaded' })
    const search = kiosk.page.getByPlaceholder('Search by Song Title or Artist...')
    await search.waitFor({ state: 'visible', timeout: 20000 })
    await search.fill('Bohemian Rhapsody')
    const song = kiosk.page.getByText('Bohemian Rhapsody', { exact: true })
    await song.waitFor({ state: 'visible', timeout: 15000 })
    await song.click()

    const request = kiosk.page.getByRole('dialog', { name: 'Request Song' })
    await request.waitFor({ state: 'visible' })
    await request.locator('#kiosk-singer-name').fill('Alice')
    await runner.snap(
      'kiosk-request-sheet',
      'Alice enters a request on the venue tablet',
      'Tap a song on the kiosk to open the touchscreen Request Song sheet and enter the singer\'s name.',
      ['kiosk']
    )
    const submitResponse = kiosk.page.waitForResponse(
      (response) => response.url().includes('/requests') && response.request().method() === 'POST'
    )
    await request.getByRole('button', { name: /Send Request/i }).click()
    const submitted = await submitResponse
    assert.equal(submitted.status(), 201, 'Kiosk request is accepted by the API')
    const payload = await submitted.json()
    assert.equal(payload.singer_name, 'Alice')
    assert.equal(payload.song_title, 'Bohemian Rhapsody')
    await kiosk.page.getByRole('heading', { name: "You're In Line, Alice!" }).waitFor()
    await runner.snap(
      'patron-request-success',
      'Kiosk confirms Alice is in line',
      'Sending the request displays a clear confirmation screen for Alice while routing her song straight to Trent\'s queue.',
      ['host', 'kiosk']
    )

    await kiosk.page.getByRole('button', { name: /All Done! Next Singer/i }).click()
    await search.waitFor({ state: 'visible' })
    await kiosk.page.waitForFunction(() => document.querySelector('input[placeholder="Search by Song Title or Artist..."]')?.value === '')

    await search.fill('Bohemian Rhapsody')
    await song.waitFor({ state: 'visible', timeout: 15000 })
    await song.click()
    const secondRequest = kiosk.page.getByRole('dialog', { name: 'Request Song' })
    await secondRequest.locator('#kiosk-singer-name').fill('Bob')
    await kiosk.page.waitForFunction(
      () => !document.querySelector('[aria-labelledby="kiosk-request-title"]') ||
        document.querySelector('#kiosk-singer-name')?.value === 'Bob',
      null,
      { timeout: 5000 }
    )
    await kiosk.page.waitForFunction(
      () => document.querySelector('#kiosk-singer-name') === null &&
        document.querySelector('input[placeholder="Search by Song Title or Artist..."]')?.value === '',
      null,
      { timeout: 52000 }
    )
    await runner.snap(
      'idle-session-reset',
      '45-second inactivity timer clears Bob\'s abandoned search',
      'If a patron walks away mid-request, the kiosk automatically closes the sheet and clears the search bar after 45 seconds.',
      ['kiosk']
    )

    await kiosk.page.locator('button[title="Host Exit Kiosk"]').click()
    const exitModal = kiosk.page.getByRole('dialog', { name: 'Exit Kiosk Mode' })
    await exitModal.waitFor({ state: 'visible' })
    await exitModal.locator('#kiosk-exit-pin').fill('2468')
    await runner.snap(
      'kiosk-exit-pin',
      'Trent enters the host PIN to exit Kiosk Mode',
      'Leaving the locked kiosk screen requires the show\'s configured 4-digit host PIN.',
      ['kiosk']
    )
    const pinResponse = kiosk.page.waitForResponse(
      (response) => response.url().includes('/kiosk/verify-pin') && response.request().method() === 'POST'
    )
    await exitModal.getByRole('button', { name: 'Unlock' }).click()
    const verified = await pinResponse
    assert.equal(verified.status(), 204, 'Configured host PIN exits kiosk mode')
    await kiosk.page.waitForURL((url) => url.pathname === '/')
    await runner.snap('pin-unlocked', 'Unlocking returns the tablet to standard navigation', 'Once the PIN is verified, the tablet exits kiosk lockdown.', ['kiosk'])
  } finally {
    if (show && !config.keepEvent) {
      await hostDeleteEventViaApi(host, show.eventId, Array.from(runner.actors.values()))
    }
  }
}
