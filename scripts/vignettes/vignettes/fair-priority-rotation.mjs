/**
 * Scene: A Fair Priority night where newcomers get a fair shot without jumping the people on deck.
 *
 * User stories
 * - As a host, I want returning singers ordered by who sang least recently so that the night stays fair.
 * - As a first-time singer, I want to be placed fairly among regulars so that I don't wait all night.
 * - As a host, I want the called and on-deck singers protected from reordering so that nobody is bumped at the mic.
 * - As a host, I want private singer weights so that I can nudge the rotation without singers seeing it.
 *
 * Users: the bootstrapped vignette host plus anonymous guests; the show is deleted at the end.
 */
import assert from 'node:assert/strict'
import { DEFAULT_VENUE, WRITE_IN_SONGS, makeCast } from '../lib/cast.mjs'
import {
  createShowViaUI,
  ensureHostLoggedIn,
  hostActionOnSingerCard,
  hostDeleteEventViaApi,
  singerCloseQueueModal,
  singerJoinShow,
  singerOpenQueueModal,
  singerSubmitWriteInSong,
  assertStageBoard,
} from '../lib/micup.mjs'

export const name = 'fair-priority-rotation'
export const meta = {
  title: 'Fair Priority Rotation, Stage Protection & Private Weights',
  category: 'Queue & Rotation',
  order: 5,
  audience: 'Hosts (KJs)',
  docsSection: 'kj-guide',
  summary:
    'Watch Fair Priority interleave returning singers by who sang least recently, place newcomers Frank and Grace ahead of repeat singers while protecting the top 3 stage slots, and apply private host weights for Heidi.',
  cast: makeCast(['trent', 'alice', 'bob', 'charlie', 'dave', 'eve', 'frank', 'grace', 'heidi']),
}

async function assertQueue(host, stage, eventId, expected, onStage = false) {
  await host.page.waitForFunction((names) => {
    const cards = Array.from(document.querySelectorAll('.kj-request-card'))
    return cards.length === names.length && cards.every((card, index) =>
      Array.from(card.querySelectorAll('span')).some((span) => span.textContent.trim() === names[index])
    )
  }, expected, { timeout: 15000 })

  const response = await stage.page.request.get(`/api/v1/events/${eventId}/queue`)
  assert.equal(response.status(), 200, 'Public queue is available')
  const body = await response.json()
  assert.equal(body.rotation_mode, 'fair_priority')
  assert.equal(body.auto_accept, true)
  assert.deepEqual(body.queue.map((row) => row.singer_name), expected)
  assert.equal(Object.hasOwn(body, 'singer_weights'), false, 'Weights are private to the host')
  if (onStage) assert.equal(body.queue[0].status, 'up_next', `${expected[0]} is called to stage`)

  if (expected.length >= 3) {
    await assertStageBoard(stage, expected, { onStage })
  }
}

export async function run(runner, config) {
  const host = await runner.addActor('host', { label: 'Trent · Host Desk', role: 'host', storageStatePath: config.hostStorageState })
  const stage = await runner.addActor('stage', { label: 'Stage TV', role: 'stage' })
  const singers = {}
  for (const singerName of ['Alice', 'Bob', 'Charlie', 'Dave', 'Eve', 'Frank', 'Grace', 'Heidi']) {
    singers[singerName] = await runner.addActor(singerName, { label: `${singerName} · Phone`, role: 'mobile' })
  }

  let show
  let songNumber = 0
  async function submit(singerName) {
    const singer = singers[singerName]
    await singerCloseQueueModal(singer)
    const pick = WRITE_IN_SONGS[songNumber % WRITE_IN_SONGS.length]
    songNumber++
    const result = await singerSubmitWriteInSong(singer, {
      songTitle: pick.title,
      artistName: pick.artist,
      singerName,
    })
    assert.equal(result.ok, true, `${singerName} submitted a request (HTTP ${result.status})`)
    assert.equal(result.payload?.status, 'accepted', `${singerName}'s request bypassed staging`)
  }

  try {
    await ensureHostLoggedIn(host, { email: config.hostEmail, password: config.hostPassword })
    show = await createShowViaUI(host, {
      venueName: DEFAULT_VENUE,
      showTitle: 'Fair Priority Night',
      songbookName: config.songbookName,
      rotationMode: 'fair_priority',
      autoAccept: true,
      allowWriteIns: true,
    })
    await Promise.all([
      stage.page.goto(`/stage/event/${show.eventId}`),
      singerJoinShow(singers.Alice, show.joinCode),
      // Direct event links give the other isolated browsers the same show without using the shared join quota.
      ...Object.values(singers).slice(1).map((singer) => singer.page.goto(`/event/${show.eventId}`)),
    ])

    for (const singerName of ['Alice', 'Bob']) {
      await submit(singerName)
      await hostActionOnSingerCard(host, singerName, 'Call to Stage')
      await assertQueue(host, stage, show.eventId, [singerName], true)
      await hostActionOnSingerCard(host, singerName, 'Done')
      await assertQueue(host, stage, show.eventId, [])
    }
    await runner.snap('first-turns-completed', 'Alice sang earlier than Bob', 'Both Alice and Bob have finished their first songs of the night, with Alice finishing first.', ['host', 'stage'])

    const protectedSingers = ['Charlie', 'Dave', 'Eve']
    for (const singerName of protectedSingers) await submit(singerName)
    await hostActionOnSingerCard(host, 'Charlie', 'Call to Stage')
    await submit('Bob')
    await submit('Alice')
    await assertQueue(host, stage, show.eventId, [...protectedSingers, 'Alice', 'Bob'], true)
    await runner.snap('least-recently-sung', 'Fair Priority places Alice ahead of Bob', 'Even though Bob submitted his second song first, Alice sang longer ago so she moves ahead while Charlie, Dave, and Eve stay protected on stage and on deck.', ['host', 'stage'])

    await submit('Frank')
    await assertQueue(host, stage, show.eventId, [...protectedSingers, 'Frank', 'Alice', 'Bob'], true)
    await singerOpenQueueModal(singers.Frank)
    await singers.Frank.page.getByText(/#4 in line/).first().waitFor({ state: 'visible', timeout: 15000 })
    await runner.snap('newcomer-placement', 'Newcomer Frank joins 4th behind the stage trio', 'First-time singer Frank weaves ahead of returning singers Alice and Bob without disturbing the top three stage spots.', ['host', 'stage', 'Frank'])

    await submit('Grace')
    await assertQueue(host, stage, show.eventId, [...protectedSingers, 'Frank', 'Grace', 'Alice', 'Bob'], true)
    await runner.snap('newcomer-tie', 'Second newcomer Grace queues behind Frank', 'When two newcomers tie in priority, Fair Priority keeps them in arrival order.', ['host', 'stage'])

    await host.page.getByRole('button', { name: /^Weights$/ }).click()
    const weights = host.page.getByRole('dialog', { name: 'Private Singer Weights' })
    await weights.getByRole('button', { name: 'Increase new singer weight' }).click()
    await weights.getByText('+4', { exact: true }).waitFor({ state: 'visible' })
    const newSinger = weights.getByLabel('Add or pre-set a singer')
    await newSinger.fill('Heidi')
    await newSinger.press('Enter')
    await weights.getByText('Heidi', { exact: true }).waitFor({ state: 'visible' })
    await runner.snap(
      'weights-dialog',
      'Trent sets a private rotation weight for Heidi',
      'Private Singer Weights lets the host boost or cool down a singer without exposing weights to the room.',
      ['host']
    )
    const saveResponse = host.page.waitForResponse((response) =>
      new URL(response.url()).pathname === `/api/v1/events/${show.eventId}` &&
      response.request().method() === 'PATCH'
    )
    await weights.getByRole('button', { name: 'Save Weights' }).click()
    const saved = await saveResponse
    assert.deepEqual(saved.request().postDataJSON().singer_weights, { heidi: 4 }, 'Host submitted the new weight')
    assert.equal(saved.ok(), true, `Host saved the weight (HTTP ${saved.status()})`)
    assert.deepEqual((await saved.json()).singer_weights, { heidi: 4 }, 'Host response confirms the new weight')
    await weights.waitFor({ state: 'hidden' })

    await submit('Heidi')
    await assertQueue(host, stage, show.eventId, [...protectedSingers, 'Heidi', 'Frank', 'Grace', 'Alice', 'Bob'], true)
    await singers.Frank.page.getByText(/#5 in line/).first().waitFor({ state: 'visible', timeout: 15000 })
    await runner.snap('private-weight-placement', 'Heidi enters 4th while public views stay clean', 'Heidi\'s private boost places her after the protected stage trio and ahead of Frank, while Stage TV and phones show no weight badges.', ['host', 'stage', 'Frank'])
  } finally {
    if (show && !config.keepEvent) {
      await hostDeleteEventViaApi(host, show.eventId, Array.from(runner.actors.values()))
    }
  }
}
