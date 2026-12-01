/**
 * Scene: A busy night where the host reshuffles the queue, a singer's phone drops off Wi-Fi, and the show is restarted.
 *
 * User stories
 * - As a host, I want to move a request up while the called singer stays first so that I can fix the order on the fly.
 * - As a singer whose phone went offline, I want my spot to refresh when I reconnect so that I know where I stand.
 * - As a singer, I want to see when the show has ended so that I stop waiting.
 * - As a host, I want to restart an ended show without clearing the queue so that a mistaken End doesn't cost anyone their spot.
 * - As a host, I want saved queue links to reopen the show they point to so that I can find its rotation again.
 *
 * Users: the bootstrapped vignette host plus anonymous guests; the show is deleted at the end.
 */
import assert from 'node:assert/strict'
import {
  createShowViaUI,
  ensureHostLoggedIn,
  hostDeleteEventViaApi,
  hostEndShowViaUI,
  singerOpenEvent,
  singerOpenQueueModal,
  singerSubmitWriteInSong,
  assertStageBoard,
} from '../lib/micup.mjs'

export const name = 'host-reorder-and-reconnection'

async function assertQueue(stage, eventId, expected, expectOnStage = false) {
  const response = await stage.page.request.get(`/api/v1/events/${eventId}/queue`)
  assert.equal(response.status(), 200, 'Public queue is available')
  const body = await response.json()
  assert.deepEqual(body.queue.map((request) => request.singer_name), expected)
  if (expectOnStage) assert.equal(body.queue[0]?.status, 'up_next', `${expected[0]} remains called to stage`)
  return body.queue
}

export async function run(runner, config) {
  const host = await runner.addActor('host', {
    label: 'Host (KJ Desktop)',
    role: 'host',
    storageStatePath: config.hostStorageState,
  })
  const stage = await runner.addActor('stage', { label: 'Stage TV', role: 'stage' })
  const singers = {}
  for (const name of ['Avery', 'Blake', 'Casey', 'Drew']) {
    singers[name] = await runner.addActor(name, { label: name, role: 'mobile' })
  }

  let show
  let otherShow
  let songNumber = 0
  let singerOffline = false

  try {
    await ensureHostLoggedIn(host, { email: config.hostEmail, password: config.hostPassword })
    show = await createShowViaUI(host, {
      venueName: 'Vignette Host Reorder',
      songbookName: config.songbookName,
      rotationMode: 'fcfs',
      autoAccept: true,
      allowWriteIns: true,
    })
    await Promise.all([
      stage.page.goto(`/stage/event/${show.eventId}`),
      ...Object.values(singers).map((singer) => singerOpenEvent(singer, show.eventId)),
    ])

    for (const [singerName, singer] of Object.entries(singers)) {
      const result = await singerSubmitWriteInSong(singer, {
        songTitle: `Vignette ${show.joinCode} Song ${++songNumber}`,
        artistName: 'Vignette Host Reorder',
        singerName,
      })
      assert.equal(result.status, 201, `${singerName} request is accepted`)
    }

    await host.page.waitForFunction(
      () => document.querySelectorAll('.kj-request-card').length === 4,
      null,
      { timeout: 15000 }
    )
    const firstQueue = await assertQueue(stage, show.eventId, ['Avery', 'Blake', 'Casey', 'Drew'])
    const callResponse = host.page.waitForResponse(
      (response) => response.url().endsWith(`/api/v1/events/${show.eventId}/requests/${firstQueue[0].id}`) &&
        response.request().method() === 'PATCH'
    )
    const averyCard = host.page.locator('.kj-request-card').filter({ hasText: 'Avery' })
    await averyCard.getByRole('button', { name: /Call to Stage/i }).click()
    const called = await callResponse
    assert.equal(called.status(), 200, 'Host can call the first singer to stage')
    assert.equal((await called.json()).status, 'up_next')
    await assertQueue(stage, show.eventId, ['Avery', 'Blake', 'Casey', 'Drew'], true)
    await singerOpenQueueModal(singers.Blake)
    await singers.Blake.page.getByText(/#2 in line/).first().waitFor({ state: 'visible' })

    singerOffline = true
    singers.Blake.expectedOffline = true
    await singers.Blake.context.setOffline(true)
    const reorderResponse = host.page.waitForResponse(
      (response) => response.url().endsWith(`/api/v1/events/${show.eventId}/requests/reorder`) &&
        response.request().method() === 'POST'
    )
    const caseyCard = host.page.locator('.kj-request-card').filter({ hasText: 'Casey' })
    await caseyCard.getByRole('button', { name: 'Move request up' }).click()
    const reordered = await reorderResponse
    assert.equal(reordered.status(), 200, 'Host reorder is committed')

    const expected = ['Avery', 'Casey', 'Blake', 'Drew']
    await assertQueue(stage, show.eventId, expected, true)
    await assertStageBoard(stage, expected, { onStage: true })
    await runner.snap(
      'host-reorders-around-stage-lock',
      'Host moves Casey ahead while Avery stays on stage',
      'The host reorder changes the active queue without displacing the called performer.',
      ['host', 'stage']
    )

    await singers.Blake.context.setOffline(false)
    singerOffline = false
    singers.Blake.expectedOffline = false
    await singers.Blake.page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await singers.Blake.page.getByText(/#3 in line/).first().waitFor({ state: 'visible', timeout: 15000 })
    await runner.snap(
      'singer-reconnects-to-updated-queue',
      'Singer reconnects and receives the latest queue position',
      'After network recovery, visibility-triggered full sync updates Blake from #2 to #3.',
      ['host', 'stage', 'Blake']
    )

    await hostEndShowViaUI(host)
    await singers.Blake.page.getByText('Show Ended', { exact: true }).first()
      .waitFor({ state: 'visible', timeout: 15000 })
    await stage.page.getByTestId('stage-ended').waitFor({ state: 'visible', timeout: 15000 })
    assert.equal(await stage.page.getByTestId('stage-qr').count(), 0, 'Ended TV hides the join QR')
    await runner.snap(
      'show-ended-for-singer',
      'The singer and TV see the show close',
      'The singer view and the TV both show a clean ended state (no stage singer, no QR) before the host reopens it.',
      ['host', 'stage', 'Blake']
    )

    otherShow = await createShowViaUI(host, { venueName: 'Another Vignette Show', songbookName: config.songbookName })
    for (const prefix of ['/kj/queue', '/kj/queue/event']) {
      await host.page.goto(`/kj/queue?id=${encodeURIComponent(otherShow.eventId)}`)
      await host.page.getByTestId('host-join-code').filter({ hasText: otherShow.joinCode }).waitFor()
      await host.page.evaluate((destination) => {
        window.history.pushState({}, '', destination)
        window.dispatchEvent(new PopStateEvent('popstate'))
      }, `${prefix}/${encodeURIComponent(show.eventId)}`)
      await host.page.getByTestId('host-join-code').filter({ hasText: show.joinCode }).waitFor()
      await host.page.getByRole('button', { name: /Restart Show$/ }).waitFor()
    }
    await runner.snap(
      'legacy-queue-links',
      'Saved queue links reopen the intended show',
      'Both legacy URLs select the ended show while another show is live.',
      ['host']
    )

    await host.page.getByRole('button', { name: /Restart Show$/ }).click()
    const restartDialog = host.page.getByRole('dialog', { name: /Restart/ })
    await restartDialog.getByRole('checkbox', { name: /Start with a fresh queue/ }).uncheck()
    await runner.snap(
      'restart-show-dialog',
      'Host chooses to keep the queue on restart',
      'The Restart Show dialog with “Start with a fresh queue” unchecked.',
      ['host']
    )
    const restartResponse = host.page.waitForResponse(
      (response) => response.url().endsWith(`/api/v1/events/${show.eventId}/restart`) &&
        response.request().method() === 'POST'
    )
    await restartDialog.getByRole('button', { name: /Restart Show Now/ }).click()
    const restarted = await restartResponse
    assert.equal(restarted.status(), 200, 'Host can restart the ended show')
    assert.equal((await restarted.json()).status, 'active')
    await assertQueue(stage, show.eventId, expected, true)
    await singers.Blake.page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await singers.Blake.page.getByText(/#3 in line/).first().waitFor({ state: 'visible', timeout: 15000 })
    // The TV polls on its own timer; wait for it to pick up the reopened show.
    await stage.page.getByTestId('stage-now').waitFor({ state: 'visible', timeout: 15000 })
    await stage.page.getByTestId('stage-queue-chip').filter({ hasNotText: /Show ended/i })
      .waitFor({ state: 'visible', timeout: 15000 })
    await runner.snap(
      'show-restarted-with-queue',
      'Host reopens the show with its queue intact',
      'After restart without clearing, the called singer and queue order remain and Blake sees the restored position.',
      ['host', 'stage', 'Blake']
    )
  } finally {
    if (singerOffline) await singers.Blake.context.setOffline(false)
    for (const fixture of [otherShow, config.keepEvent ? null : show].filter(Boolean)) {
      try {
        await hostDeleteEventViaApi(host, fixture.eventId, Array.from(runner.actors.values()))
      } catch (error) {
        runner.recordFinding({ severity: 'high', category: 'cleanup.event', actor: 'host', message: error.message })
      }
    }
  }
}
