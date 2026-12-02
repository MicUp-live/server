/**
 * Scene: A Round Robin night with house rules on how many songs each singer can have waiting.
 *
 * User stories
 * - As a host, I want Round Robin to keep everyone's first song in round one so that every singer gets a turn before repeats.
 * - As a singer, I want a clear message when I hit the active-request limit so that I know to wait.
 * - As a singer, I want a clear cooldown message when I request too soon so that I know when I can ask again.
 * - As a TV, I want to show the rounds in order so that the room sees a fair rotation.
 *
 * Users: the bootstrapped vignette host plus anonymous guests; the shows are deleted at the end.
 */
import assert from 'node:assert/strict'
import { DEFAULT_VENUE, WRITE_IN_SONGS, makeCast } from '../lib/cast.mjs'
import {
  createShowViaUI,
  ensureHostLoggedIn,
  hostDeleteEventViaApi,
  singerCloseQueueModal,
  singerOpenEvent,
  singerSubmitWriteInSong,
} from '../lib/micup.mjs'

export const name = 'round-robin-and-admission'
export const meta = {
  title: 'Round Robin Rounds, Active Limits & Submission Cooldowns',
  category: 'Queue & Rotation',
  order: 6,
  audience: 'Hosts (KJs)',
  docsSection: 'kj-guide',
  summary:
    'See how Round Robin stacks second requests into Round 2, how an active-request limit stops double-booking, and how submission cooldowns pace requests.',
  cast: makeCast([
    'trent',
    'alice',
    'bob',
    { name: 'Alice (2nd Tab)', role: 'Cooldown Check', description: 'Submits a rapid back-to-back request as Alice to show the cooldown timer.' },
  ]),
}

async function publicQueue(stage, eventId) {
  const response = await stage.page.request.get(`/api/v1/events/${eventId}/queue`)
  assert.equal(response.status(), 200, 'Public queue is available')
  return (await response.json()).queue
}

export async function run(runner, config) {
  const host = await runner.addActor('host', {
    label: 'Trent · Host Desk',
    role: 'host',
    storageStatePath: config.hostStorageState,
  })
  const stage = await runner.addActor('stage', { label: 'Stage TV', role: 'stage' })
  const singers = {
    Alice: await runner.addActor('Alice', { label: 'Alice · Phone', role: 'mobile' }),
    Bob: await runner.addActor('Bob', { label: 'Bob · Phone', role: 'mobile' }),
    CooldownProbe: await runner.addActor('cooldown-probe', { label: 'Alice · Second Tab', role: 'mobile' }),
  }
  const shows = []
  let songNumber = 0

  async function submit(singerName, singer) {
    await singerCloseQueueModal(singer)
    const pick = WRITE_IN_SONGS[songNumber % WRITE_IN_SONGS.length]
    songNumber++
    const result = await singerSubmitWriteInSong(singer, {
      songTitle: pick.title,
      artistName: pick.artist,
      singerName,
    })
    assert.equal(result.status, 201, `${singerName} request is accepted`)
  }

  try {
    await ensureHostLoggedIn(host, { email: config.hostEmail, password: config.hostPassword })
    let show = await createShowViaUI(host, {
      venueName: DEFAULT_VENUE,
      showTitle: 'Round Robin Night',
      songbookName: config.songbookName,
      rotationMode: 'round_robin',
      autoAccept: true,
      allowWriteIns: true,
    })
    shows.push(show)
    await Promise.all([
      stage.page.goto(`/stage/event/${show.eventId}`),
      ...Object.values(singers).map((singer) => singerOpenEvent(singer, show.eventId)),
    ])

    await submit('Alice', singers.Alice)
    await submit('Bob', singers.Bob)
    assert.deepEqual(
      (await publicQueue(stage, show.eventId)).map(({ singer_name, round }) => [singer_name, round]),
      [['Alice', 1], ['Bob', 1]],
      'First submissions from each singer occupy round one in submission order'
    )

    await submit('Alice', singers.Alice)
    await submit('Bob', singers.Bob)
    assert.deepEqual(
      (await publicQueue(stage, show.eventId)).map(({ singer_name, round }) => [singer_name, round]),
      [['Alice', 1], ['Bob', 1], ['Alice', 2], ['Bob', 2]],
      'Repeat submissions are assigned to the next round without displacing round one'
    )
    await runner.snap(
      'round-two-reserve',
      'Repeat requests stack cleanly into Round 2',
      'Alice and Bob keep their Round 1 order while their second songs queue into Round 2 on both Trent\'s board and the Stage TV.',
      ['host', 'stage', 'Alice', 'Bob']
    )

    show = await createShowViaUI(host, {
      venueName: DEFAULT_VENUE,
      showTitle: 'One-at-a-Time Night',
      songbookName: config.songbookName,
      autoAccept: true,
      allowWriteIns: true,
      maxActivePerSinger: 1,
    })
    shows.push(show)
    await Promise.all([
      stage.page.goto(`/stage/event/${show.eventId}`),
      singerOpenEvent(singers.Alice, show.eventId),
    ])
    await submit('Alice', singers.Alice)
    await singerCloseQueueModal(singers.Alice)
    const limitAlert = /already have 1 active request/i
    const clearLimit = runner.expectFailure({
      actor: 'Alice', method: 'POST', status: 409,
      url: new RegExp(`/events/${show.eventId}/requests$`), alert: limitAlert,
    })
    const limited = await singerSubmitWriteInSong(singers.Alice, {
      songTitle: WRITE_IN_SONGS[8].title,
      artistName: WRITE_IN_SONGS[8].artist,
      singerName: 'Alice',
    })
    assert.equal(limited.status, 409)
    assert.equal(limited.payload?.error, 'max_active_limit')
    assert.equal((await publicQueue(stage, show.eventId)).length, 1, 'Rejected limit request is not admitted')
    await singers.Alice.page.getByRole('alert').filter({ hasText: limitAlert }).waitFor()
    await runner.snap(
      'active-request-limit',
      'Enforcing a per-singer active request limit',
      'When Trent limits singers to 1 active song, Alice\'s second request shows a clear limit notice and leaves the queue unchanged.',
      ['host', 'Alice']
    )
    clearLimit()

    show = await createShowViaUI(host, {
      venueName: DEFAULT_VENUE,
      showTitle: 'Cooldown Night',
      songbookName: config.songbookName,
      autoAccept: true,
      allowWriteIns: true,
      submissionDelay: 30,
    })
    shows.push(show)
    await Promise.all([
      stage.page.goto(`/stage/event/${show.eventId}`),
      singerOpenEvent(singers.Alice, show.eventId),
    ])
    await submit('Alice', singers.Alice)
    await singerOpenEvent(singers.CooldownProbe, show.eventId)
    const cooldownAlert = /please wait \d+ second\(s\) before submitting another request/i
    const clearCooldown = runner.expectFailure({
      actor: 'cooldown-probe', method: 'POST', status: 429,
      url: new RegExp(`/events/${show.eventId}/requests$`), alert: cooldownAlert,
    })
    const cooledDown = await singerSubmitWriteInSong(singers.CooldownProbe, {
      songTitle: WRITE_IN_SONGS[9].title,
      artistName: WRITE_IN_SONGS[9].artist,
      singerName: 'Alice',
    })
    assert.equal(cooledDown.status, 429)
    assert.equal(cooledDown.payload?.error, 'submission_cooldown')
    assert.ok(cooledDown.payload?.seconds_remaining > 0)
    assert.equal((await publicQueue(stage, show.eventId)).length, 1, 'Rejected cooldown request is not admitted')
    await singers.CooldownProbe.page.getByRole('alert').filter({ hasText: cooldownAlert }).waitFor()
    await runner.snap(
      'submission-cooldown',
      'Enforcing a cooldown delay between requests',
      'With a 30-second cooldown configured, an immediate second request displays the remaining wait time.',
      ['host', 'cooldown-probe']
    )
    clearCooldown()
  } finally {
    if (!config.keepEvent) {
      for (const show of shows.reverse()) {
        await hostDeleteEventViaApi(host, show.eventId, Array.from(runner.actors.values()))
      }
    }
  }
}
