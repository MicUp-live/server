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
import { DEFAULT_VENUE, WRITE_IN_SONGS, makeCast } from '../lib/cast.mjs'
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
export const meta = {
  title: 'Reordering the Queue, Offline Reconnection & Show Restart',
  category: 'Queue & Rotation',
  order: 7,
  audience: 'Hosts & Singers',
  docsSection: 'kj-guide',
  summary:
    'Follow KJ Trent as he moves Charlie ahead of Bob without disturbing Alice on stage, watch Bob reconnect after a Wi-Fi drop to see his updated spot, and reopen an ended show with the queue intact.',
  cast: makeCast(['trent', 'alice', 'bob', 'charlie', 'dave']),
}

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
    label: 'Trent · Host Desk',
    role: 'host',
    storageStatePath: config.hostStorageState,
  })
  const stage = await runner.addActor('stage', { label: 'Stage TV', role: 'stage' })
  const singers = {}
  for (const name of ['Alice', 'Bob', 'Charlie', 'Dave']) {
    singers[name] = await runner.addActor(name, { label: `${name} · Phone`, role: 'mobile' })
  }

  let show
  let otherShow
  let songNumber = 0
  let singerOffline = false

  try {
    await ensureHostLoggedIn(host, { email: config.hostEmail, password: config.hostPassword })
    show = await createShowViaUI(host, {
      venueName: DEFAULT_VENUE,
      showTitle: 'Saturday Night Live',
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
      const pick = WRITE_IN_SONGS[songNumber % WRITE_IN_SONGS.length]
      songNumber++
      const result = await singerSubmitWriteInSong(singer, {
        songTitle: pick.title,
        artistName: pick.artist,
        singerName,
      })
      assert.equal(result.status, 201, `${singerName} request is accepted`)
    }

    await host.page.waitForFunction(
      () => document.querySelectorAll('.kj-request-card').length === 4,
      null,
      { timeout: 15000 }
    )
    const firstQueue = await assertQueue(stage, show.eventId, ['Alice', 'Bob', 'Charlie', 'Dave'])
    const callResponse = host.page.waitForResponse(
      (response) => response.url().endsWith(`/api/v1/events/${show.eventId}/requests/${firstQueue[0].id}`) &&
        response.request().method() === 'PATCH'
    )
    const aliceCard = host.page.locator('.kj-request-card').filter({ hasText: 'Alice' })
    await aliceCard.getByRole('button', { name: /Call to Stage/i }).click()
    const called = await callResponse
    assert.equal(called.status(), 200, 'Host can call the first singer to stage')
    assert.equal((await called.json()).status, 'up_next')
    await assertQueue(stage, show.eventId, ['Alice', 'Bob', 'Charlie', 'Dave'], true)
    await singerOpenQueueModal(singers.Bob)
    await singers.Bob.page.getByText(/#2 in line/).first().waitFor({ state: 'visible' })

    singerOffline = true
    singers.Bob.expectedOffline = true
    await singers.Bob.context.setOffline(true)
    const reorderResponse = host.page.waitForResponse(
      (response) => response.url().endsWith(`/api/v1/events/${show.eventId}/requests/reorder`) &&
        response.request().method() === 'POST'
    )
    const charlieCard = host.page.locator('.kj-request-card').filter({ hasText: 'Charlie' })
    await charlieCard.getByRole('button', { name: 'Move request up' }).click()
    const reordered = await reorderResponse
    assert.equal(reordered.status(), 200, 'Host reorder is committed')

    const expected = ['Alice', 'Charlie', 'Bob', 'Dave']
    await assertQueue(stage, show.eventId, expected, true)
    await assertStageBoard(stage, expected, { onStage: true })
    await runner.snap(
      'host-reorders-around-stage-lock',
      'Trent moves Charlie up while Alice stays on stage',
      'Reordering updates the waiting lineup on both the host queue and Stage TV without bumping Alice from the mic.',
      ['host', 'stage']
    )

    await singers.Bob.context.setOffline(false)
    singerOffline = false
    singers.Bob.expectedOffline = false
    await singers.Bob.page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await singers.Bob.page.getByText(/#3 in line/).first().waitFor({ state: 'visible', timeout: 15000 })
    await runner.snap(
      'singer-reconnects-to-updated-queue',
      'Bob\'s phone reconnects and catches up with the queue',
      'When Bob\'s phone comes back online, MicUp automatically refreshes his queue position from #2 to #3.',
      ['host', 'stage', 'Bob']
    )

    await hostEndShowViaUI(host)
    await singers.Bob.page.getByText('Show Ended', { exact: true }).first()
      .waitFor({ state: 'visible', timeout: 15000 })
    await stage.page.getByTestId('stage-ended').waitFor({ state: 'visible', timeout: 15000 })
    assert.equal(await stage.page.getByTestId('stage-qr').count(), 0, 'Ended TV hides the join QR')
    await runner.snap(
      'show-ended-for-singer',
      'Stage TV and phones reflect when a show ends',
      'Ending the show clears the Stage TV join QR and shows Bob that the night has wrapped up.',
      ['host', 'stage', 'Bob']
    )

    otherShow = await createShowViaUI(host, {
      venueName: DEFAULT_VENUE,
      showTitle: 'Sunday Open Mic',
      songbookName: config.songbookName,
    })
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
      'Reopening a previous show directly from a queue link',
      'Opening an earlier show\'s queue link switches straight back to it—even while another show is open—and offers Restart Show.',
      ['host']
    )

    await host.page.getByRole('button', { name: /Restart Show$/ }).click()
    const restartDialog = host.page.getByRole('dialog', { name: /Restart/ })
    await restartDialog.getByRole('checkbox', { name: /Start with a fresh queue/ }).uncheck()
    await runner.snap(
      'restart-show-dialog',
      'Choosing to keep the existing queue when restarting',
      'Unchecking "Start with a fresh queue" lets Trent reopen an accidentally ended show without losing anyone\'s spot.',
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
    await singers.Bob.page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await singers.Bob.page.getByText(/#3 in line/).first().waitFor({ state: 'visible', timeout: 15000 })
    // The TV polls on its own timer; wait for it to pick up the reopened show.
    await stage.page.getByTestId('stage-now').waitFor({ state: 'visible', timeout: 15000 })
    await stage.page.getByTestId('stage-queue-chip').filter({ hasNotText: /Show ended/i })
      .waitFor({ state: 'visible', timeout: 15000 })
    await runner.snap(
      'show-restarted-with-queue',
      'The reopened show restores the queue everywhere',
      'Alice remains on stage, Charlie and Bob stay in order, and the Stage TV and Bob\'s phone immediately resume.',
      ['host', 'stage', 'Bob']
    )
  } finally {
    if (singerOffline) await singers.Bob.context.setOffline(false)
    for (const fixture of [otherShow, config.keepEvent ? null : show].filter(Boolean)) {
      try {
        await hostDeleteEventViaApi(host, fixture.eventId, Array.from(runner.actors.values()))
      } catch (error) {
        runner.recordFinding({ severity: 'high', category: 'cleanup.event', actor: 'host', message: error.message })
      }
    }
  }
}
