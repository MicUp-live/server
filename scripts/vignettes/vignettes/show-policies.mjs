/**
 * Scene: A night where singers swap songs before they are called and the host handles a singer who stepped out.
 *
 * User stories
 * - As a singer, I want to swap my song before I'm called and keep my spot so that I can change my mind.
 * - As a host, I want swaps locked once a singer is called so that the stage isn't disrupted.
 * - As a host, I want to defer an absent singer a few spots without marking them done so that they don't lose their turn.
 * - As a host, I want to turn song swaps off in Show Settings so that I can run a stricter night.
 * - As a host, I want to edit the venue name, show title, and join code in Show Settings so that live room displays update together.
 *
 * Users: the bootstrapped vignette host plus anonymous guests; the show is deleted at the end.
 */
import assert from 'node:assert/strict'
import { DEFAULT_SHOW_TITLE, DEFAULT_VENUE, WRITE_IN_SONGS, makeCast } from '../lib/cast.mjs'
import {
  createShowViaUI,
  ensureHostLoggedIn,
  hostActionOnSingerCard,
  hostDeleteEventViaApi,
  singerCloseQueueModal,
  singerJoinShow,
  singerOpenQueueModal,
  singerSubmitWriteInSong,
} from '../lib/micup.mjs'

export const name = 'show-policies'
export const meta = {
  title: 'Pre-Call Song Swaps, Absent Deferral & Live Show Settings',
  category: 'Host Operations',
  order: 4,
  audience: 'Hosts & Singers',
  docsSection: 'kj-guide',
  summary:
    'See how Alice swaps her song before being called without losing #1, how calling her to stage locks the swap, how Trent defers an absent singer down 3 spots, and how Show Settings update venue details live.',
  cast: makeCast(['trent', 'alice', 'bob', 'charlie', 'dave', 'eve']),
}

async function assertQueueOrder(host, stage, eventId, expectedSingers, { firstUpNext = false } = {}) {
  await host.page.waitForFunction((names) => {
    const cards = Array.from(document.querySelectorAll('.kj-request-card'))
    return cards.length === names.length && cards.every((card, idx) =>
      Array.from(card.querySelectorAll('span')).some((span) => span.textContent.trim() === names[idx])
    )
  }, expectedSingers, { timeout: 15000 })

  const response = await stage.page.request.get(`/api/v1/events/${eventId}/queue`)
  assert.equal(response.status(), 200, 'Public queue is available')
  const body = await response.json()
  assert.deepEqual(body.queue.map((row) => row.singer_name), expectedSingers, 'Public queue order matches expected')
  if (firstUpNext) {
    assert.equal(body.queue[0]?.status, 'up_next', `${expectedSingers[0]} is called to stage`)
  } else if (body.queue.length > 0) {
    assert.notEqual(body.queue[0]?.status, 'up_next', `${expectedSingers[0]} is not up_next`)
  }
  return body
}

export async function run(runner, config) {
  const host = await runner.addActor('host', { label: 'Trent · Host Desk', role: 'host', storageStatePath: config.hostStorageState })
  const stage = await runner.addActor('stage', { label: 'Stage TV', role: 'stage' })
  const singerNames = ['Alice', 'Bob', 'Charlie', 'Dave', 'Eve']
  const singerActors = await Promise.all(
    singerNames.map((singerName) => runner.addActor(singerName, { label: `${singerName} · Phone`, role: 'mobile' }))
  )
  const singers = Object.fromEntries(singerNames.map((singerName, i) => [singerName, singerActors[i]]))

  let show
  let songNumber = 0
  async function submit(singerName, songOverride) {
    const singer = singers[singerName]
    await singerCloseQueueModal(singer)
    const fallback = WRITE_IN_SONGS[songNumber % WRITE_IN_SONGS.length]
    songNumber++
    const pick = songOverride || fallback
    const result = await singerSubmitWriteInSong(singer, {
      songTitle: pick.title,
      artistName: pick.artist,
      singerName,
    })
    assert.equal(result.ok, true, `${singerName} submitted request (HTTP ${result.status})`)
    assert.equal(result.payload?.status, 'accepted', `${singerName} auto-accepted into rotation`)
    assert.ok(result.payload?.edit_token, `${singerName} received a domain-separated edit_token`)
  }

  try {
    await ensureHostLoggedIn(host, { email: config.hostEmail, password: config.hostPassword })
    show = await createShowViaUI(host, {
      venueName: DEFAULT_VENUE,
      showTitle: DEFAULT_SHOW_TITLE,
      songbookName: config.songbookName,
      rotationMode: 'fair_priority',
      autoAccept: true,
      allowWriteIns: true,
    })

    await Promise.all([
      stage.page.goto(`/stage/event/${show.eventId}`),
      singerJoinShow(singers.Alice, show.joinCode),
      ...Object.values(singers).slice(1).map((s) => s.page.goto(`/event/${show.eventId}`)),
    ])

    await singerNames.reduce(
      (chain, singerName) =>
        chain.then(() =>
          submit(
            singerName,
            singerName === 'Alice' ? { title: 'Careless Whisper', artist: 'George Michael' } : undefined
          )
        ),
      Promise.resolve()
    )
    const initialQueue = await assertQueueOrder(host, stage, show.eventId, singerNames)
    assert.equal(initialQueue.allow_song_replacement, true, 'New shows default allow_song_replacement=true')

    // Beat 1: Alice swaps her song pre-call via the singer Queue modal while keeping #1 spot.
    await singerOpenQueueModal(singers.Alice)
    const swapBtn = singers.Alice.page.getByRole('button', { name: /Swap/i }).first()
    await swapBtn.waitFor({ state: 'visible', timeout: 15000 })
    await swapBtn.click()

    const replaceDialog = singers.Alice.page.locator('[aria-labelledby="replace-song-modal-title"]')
    await replaceDialog.waitFor({ state: 'visible', timeout: 10000 })
    await replaceDialog.locator('input[placeholder*="new song title"]').fill('Bohemian Rhapsody')
    await replaceDialog.locator('input[placeholder*="artist name"]').fill('Queen')
    await runner.snap(
      'swap-song-sheet',
      'Alice opens the Swap Song sheet before being called',
      'From her Queue drawer, Alice enters a new song title and artist before saving the change.',
      ['Alice']
    )

    const swapRespPromise = singers.Alice.page.waitForResponse((res) =>
      res.url().includes('/requests/') && res.url().endsWith('/song') && res.request().method() === 'PATCH'
    )
    await replaceDialog.getByRole('button', { name: /Save Song Change/i }).click()
    const swapResp = await swapRespPromise
    assert.equal(swapResp.status(), 200, `Pre-call song replacement succeeded (HTTP ${swapResp.status()})`)
    await replaceDialog.waitFor({ state: 'hidden', timeout: 10000 })

    // Confirm Alice is still #1 and the new title appears on Host and Singer views.
    await host.page.getByText('Bohemian Rhapsody').first().waitFor({ state: 'visible', timeout: 15000 })
    await singers.Alice.page.getByText('Bohemian Rhapsody').first().waitFor({ state: 'visible', timeout: 15000 })
    await assertQueueOrder(host, stage, show.eventId, singerNames)
    await runner.snap(
      'pre-call-song-swap',
      'Pre-call swap updates the song while keeping #1 spot',
      'Bohemian Rhapsody replaces Careless Whisper across Trent\'s board, the Stage TV, and Alice\'s phone without losing her place in line.',
      ['host', 'stage', 'Alice']
    )

    // Beat 2: Host calls Alice to stage -> Swap button locks/disappears for Alice.
    await hostActionOnSingerCard(host, 'Alice', 'Call to Stage')
    await assertQueueOrder(host, stage, show.eventId, singerNames, { firstUpNext: true })
    await singers.Alice.page.getByText(/Head to the stage|ON STAGE · Head up/).first().waitFor({ state: 'visible', timeout: 15000 })
    await swapBtn.waitFor({ state: 'hidden', timeout: 10000 })
    await runner.snap(
      'called-to-stage-locks-swap',
      'Calling Alice to stage locks self-service swaps',
      'Once Alice is On Stage, her phone shows the stage callout and hides the Swap button so the track stays fixed.',
      ['host', 'stage', 'Alice']
    )

    // Beat 3: Host clicks Defer on absent Alice -> bumps down 3 spots (between Dave and Eve),
    // returns status to accepted, and leaves Completed count at 0.
    const deferRespPromise = host.page.waitForResponse((res) =>
      res.url().includes('/requests/') && res.url().endsWith('/defer') && res.request().method() === 'POST'
    )
    await hostActionOnSingerCard(host, 'Alice', 'Defer')
    const deferResp = await deferRespPromise
    assert.equal(deferResp.status(), 200, `Host defer succeeded (HTTP ${deferResp.status()})`)

    const expectedAfterDefer = ['Bob', 'Charlie', 'Dave', 'Alice', 'Eve']
    const deferredQueue = await assertQueueOrder(host, stage, show.eventId, expectedAfterDefer, { firstUpNext: false })
    const aliceEntry = deferredQueue.queue.find((row) => row.singer_name === 'Alice')
    assert.equal(aliceEntry?.status, 'accepted', 'Deferred singer returned from up_next to accepted')
    assert.equal(aliceEntry?.song_title, 'Bohemian Rhapsody', 'Deferred singer retained swapped song')

    // Confirm History tab has 0 completed/history items (defer did not mark completed).
    await host.page.getByRole('tab', { name: /History \(0\)/i }).first().waitFor({ state: 'visible', timeout: 10000 })
    await singers.Alice.page.getByText(/#4 in line/).first().waitFor({ state: 'visible', timeout: 15000 })
    await swapBtn.waitFor({ state: 'visible', timeout: 10000 })
    await runner.snap(
      'absent-singer-deferred',
      'Deferring an absent singer moves them down 3 spots',
      'Alice stepped away, so Trent clicks Defer: Bob, Charlie, and Dave move up while Alice lands #4 without being marked sung.',
      ['host', 'stage', 'Alice']
    )

    // Beat 4: Host disables "Allow Pre-Call Song Changes" in Show Settings -> Swap button disappears for Alice.
    const settingsBtn = host.page
      .locator('.kj-qh-toolbar')
      .getByRole('button', { name: /Settings/i })
      .or(host.page.locator('button[title*="Queue rules" i]'))
      .first()
    await settingsBtn.waitFor({ state: 'visible', timeout: 10000 })
    await settingsBtn.click()
    const settingsDialog = host.page.locator('[aria-labelledby="settings-modal-title"]')
    await settingsDialog.waitFor({ state: 'visible', timeout: 10000 })
    const replacementCheckbox = settingsDialog.getByRole('checkbox', { name: /Allow Pre-Call Song Changes/i })
    assert.equal(await replacementCheckbox.isChecked(), true, 'Allow Pre-Call Song Changes starts checked')
    await replacementCheckbox.uncheck()
    await runner.snap(
      'show-settings',
      'Turning off pre-call song swaps in Show Settings',
      'Trent unchecks Allow Pre-Call Song Changes before saving the updated show rules.',
      ['host']
    )

    const saveSettingsResp = host.page.waitForResponse((res) =>
      new URL(res.url()).pathname === `/api/v1/events/${show.eventId}` && res.request().method() === 'PATCH'
    )
    await settingsDialog.getByRole('button', { name: /Save/i }).click()
    const saved = await saveSettingsResp
    assert.equal(saved.ok(), true, `Host saved settings (HTTP ${saved.status()})`)
    await settingsDialog.waitFor({ state: 'hidden', timeout: 10000 })

    // Singer queue poll picks up allow_song_replacement=false and hides Swap.
    await swapBtn.waitFor({ state: 'hidden', timeout: 15000 })
    await runner.snap(
      'song-replacement-disabled',
      'Disabling song changes hides Swap on singers\' phones',
      'After saving Show Settings, the Swap action disappears from Alice\'s Queue drawer.',
      ['host', 'Alice']
    )

    // Beat 5: Host edits Venue Name, Show Title, and Join Code in Show Settings -> all views update live.
    await singerCloseQueueModal(singers.Alice)
    await settingsBtn.click()
    await settingsDialog.waitFor({ state: 'visible', timeout: 10000 })

    const venueInput = settingsDialog.locator('input[name="venue_name"]')
    const titleInput = settingsDialog.locator('input[name="name"]')
    const joinCodeInput = settingsDialog.locator('input[name="join_code"]')
    assert.equal(await venueInput.inputValue(), DEFAULT_VENUE, 'Show Settings hydrates current venue_name')

    const updatedVenueName = 'Starlight Lounge'
    const updatedShowTitle = 'Late Night Showcase'
    const updatedJoinCode = `LATE${String(Date.now()).slice(-4)}`

    await venueInput.fill(updatedVenueName)
    await titleInput.fill(updatedShowTitle)
    await joinCodeInput.fill(updatedJoinCode)

    const saveDetailsResp = host.page.waitForResponse((res) =>
      new URL(res.url()).pathname === `/api/v1/events/${show.eventId}` && res.request().method() === 'PATCH'
    )
    await settingsDialog.getByRole('button', { name: /Save/i }).click()
    const savedDetails = await saveDetailsResp
    assert.equal(savedDetails.ok(), true, `Host saved show details (HTTP ${savedDetails.status()})`)
    const updatedPayload = await savedDetails.json()
    assert.equal(updatedPayload.venue_name, updatedVenueName, 'PATCH response returns updated venue_name')
    assert.equal(updatedPayload.name, updatedShowTitle, 'PATCH response returns updated name')
    assert.equal(updatedPayload.join_code, updatedJoinCode, 'PATCH response returns updated join_code')
    await settingsDialog.waitFor({ state: 'hidden', timeout: 10000 })

    const expectedHeaderTitle = `${updatedVenueName} — ${updatedShowTitle}`
    await host.page.locator('.kj-qh-title').filter({ hasText: expectedHeaderTitle }).waitFor({ state: 'visible', timeout: 10000 })
    await host.page.getByTestId('host-join-code').filter({ hasText: updatedJoinCode }).waitFor({ state: 'visible', timeout: 10000 })

    await stage.page.locator('.stage-subtitle').filter({ hasText: expectedHeaderTitle }).waitFor({ state: 'visible', timeout: 15000 })
    await stage.page.getByTestId('stage-qr').filter({ hasText: updatedJoinCode }).waitFor({ state: 'visible', timeout: 15000 })

    await singers.Alice.page.locator('.singer-header-title').filter({ hasText: updatedShowTitle }).waitFor({ state: 'visible', timeout: 15000 })
    await singers.Alice.page.locator('.singer-header-meta').filter({ hasText: updatedVenueName }).waitFor({ state: 'visible', timeout: 15000 })

    const newJoinResp = await stage.page.request.get(`/api/v1/join/${updatedJoinCode}`)
    assert.equal(newJoinResp.status(), 200, 'New join code resolves the updated show')
    const newJoinBody = await newJoinResp.json()
    assert.equal(newJoinBody.id, show.eventId, 'New join code resolves to the same event ID')
    assert.equal(newJoinBody.name, updatedShowTitle, 'New join code exposes updated title')
    assert.equal(newJoinBody.venue_name, updatedVenueName, 'New join code exposes updated venue_name')

    const oldJoinResp = await stage.page.request.get(`/api/v1/join/${show.joinCode}`)
    assert.equal(oldJoinResp.status(), 404, 'Old join code no longer resolves after update')

    await runner.snap(
      'show-details-updated',
      'Updating venue name, show title, and join code live',
      'Trent updates the venue, show title, and join code in Show Settings; the host desk, Stage TV, and Alice\'s phone all refresh automatically.',
      ['host', 'stage', 'Alice']
    )
  } finally {
    if (show && !config.keepEvent) {
      await hostDeleteEventViaApi(host, show.eventId, Array.from(runner.actors.values()))
    }
  }
}
