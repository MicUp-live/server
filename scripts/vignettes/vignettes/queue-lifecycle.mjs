/**
 * Scene: A full karaoke night from launch to last call across the host desk, the TV and singers' phones.
 *
 * User stories
 * - As a host, I want to launch a show with manual approval so that I review requests before they reach the rotation.
 * - As a signed-in singer, I want my name prefilled and my key change kept so that requesting is quick.
 * - As a guest singer, I want to join with a code and request without an account so that I can sing tonight.
 * - As a host, I want to accept, decline with a reason, call to stage and mark done so that the rotation keeps moving.
 * - As a host, I want to broadcast a shout-out and pause requests so that the room hears me and the queue stays manageable.
 * - As a TV, I want to show who's on stage, who's next and the join QR so that the room follows along.
 * - As a host, I want History and End Show so that I can review the night and close it cleanly.
 *
 * Users: the bootstrapped vignette host and singer plus anonymous guests; the show is deleted at the end.
 */
import assert from 'node:assert/strict'
import { DEFAULT_SHOW_TITLE, DEFAULT_VENUE, makeCast } from '../lib/cast.mjs'
import {
  createShowViaUI,
  ensureHostLoggedIn,
  hostActionOnSingerCard,
  hostBroadcastAnnouncement,
  hostDeclineSingerCard,
  hostDeleteEventViaApi,
  hostEndShowViaUI,
  hostSelectTab,
  hostTogglePause,
  loginWithPassword,
  singerCloseQueueModal,
  singerJoinShow,
  singerOpenQueueModal,
  singerSubmitSong,
  waitForPollingSync,
} from '../lib/micup.mjs'

export const name = 'queue-lifecycle'
export const description =
  'Full show lifecycle with Desktop Host, TV Stage Display, 1 Logged-in Mobile Singer, and 2 Guest Mobile Singers.'
export const meta = {
  title: 'Running a Live Karaoke Night (Start to Last Call)',
  category: 'Host Operations',
  order: 3,
  audience: 'Hosts (KJs)',
  docsSection: 'kj-guide',
  summary:
    'Follow KJ Trent from launching Friday Night Karaoke with manual staging approval through triaging requests, calling Alice and Bob to stage, broadcasting a shout-out, pausing requests, and closing the show.',
  cast: makeCast(['trent', 'alice', 'bob', 'charlie']),
}

export async function run(runner, config) {
  const {
    hostEmail,
    hostPassword,
    hostStorageState,
    singerAuthEmail,
    singerAuthPassword,
    singerAuthStorageState,
    songbookName = '',
    keepEvent = false,
  } = config

  const host = await runner.addActor('host', {
    label: 'Trent · Host Desk',
    role: 'host',
    authenticated: true,
    storageStatePath: hostStorageState,
  })

  const singerAuth = await runner.addActor('singer-auth', {
    label: 'Alice · Phone',
    role: 'mobile',
    authenticated: Boolean(singerAuthStorageState || (singerAuthEmail && singerAuthPassword)),
    storageStatePath: singerAuthStorageState,
  })

  const singerGuest1 = await runner.addActor('singer-guest-1', {
    label: 'Bob · Phone',
    role: 'mobile',
    authenticated: false,
  })

  const singerGuest2 = await runner.addActor('singer-guest-2', {
    label: 'Charlie · Phone',
    role: 'mobile',
  })

  const stage = await runner.addActor('stage', {
    label: 'Stage TV',
    role: 'stage',
    authenticated: false,
  })

  let createdEvent = null

  try {
    // 1. Authenticate Host & Logged-in Singer
    await ensureHostLoggedIn(host, { email: hostEmail, password: hostPassword })

    if (singerAuthEmail && singerAuthPassword) {
      await loginWithPassword(singerAuth, {
        email: singerAuthEmail,
        password: singerAuthPassword,
        returnTo: '/',
      })
    } else if (!singerAuthStorageState) {
      runner.recordFinding({
        severity: 'info',
        category: 'config.singer_auth_missing',
        actor: 'singer-auth',
        message:
          'No SINGER_AUTH_EMAIL/PASSWORD or storageState provided; Singer 1 is running unauthenticated for this run.',
      })
    }

    // 2. Host creates show (manual staging approval to review requests in Staging Inbox)
    createdEvent = await createShowViaUI(host, {
      venueName: DEFAULT_VENUE,
      showTitle: DEFAULT_SHOW_TITLE,
      songbookName,
      autoAccept: false,
    })

    await runner.snap(
      'show-created',
      'Trent launches Friday Night Karaoke',
      `Trent opens the live queue at ${DEFAULT_VENUE} with show code ${createdEvent.joinCode} and manual request approval enabled.`,
      ['host']
    )

    // 3. Stage display & all 3 Mobile Singers join the show
    await Promise.all([
      stage.page.goto(`/stage/event/${encodeURIComponent(createdEvent.eventId)}`, {
        waitUntil: 'domcontentloaded',
      }),
      singerJoinShow(singerAuth, createdEvent.joinCode),
      singerJoinShow(singerGuest1, createdEvent.joinCode),
      singerJoinShow(singerGuest2, createdEvent.joinCode),
    ])

    await runner.snap(
      'singers-joined',
      'Singers open the songbook and Stage TV comes online',
      'Alice, Bob, and Charlie join with the show code while the Stage TV displays the join QR and live rotation board.',
      ['host', 'stage', 'singer-auth', 'singer-guest-1', 'singer-guest-2']
    )

    // 4. Singers submit songs (spaced slightly to stay well under 12/min per-IP limit)
    const s1 = await singerSubmitSong(singerAuth, {
      searchQuery: 'Bohemian',
      singerName: 'Alice',
      songIndex: 0,
      note: 'Birthday celebration!',
    })
    if (singerAuth.authenticated && !s1.prefilledName) {
      runner.recordFinding({
        severity: 'medium',
        category: 'ux.prefill',
        actor: 'singer-auth',
        message: 'Logged-in singer screen name was NOT prefilled in SongRequestModal.',
      })
    }
    if (!s1.ok) {
      runner.recordFinding({
        severity: 'high',
        category: 'flow.submit_failed',
        actor: 'singer-auth',
        message: `Alice song submission failed with HTTP ${s1.status}`,
      })
    }

    await new Promise((r) => setTimeout(r, 1200))
    const s2 = await singerSubmitSong(singerGuest1, {
      searchQuery: 'Jolene',
      singerName: 'Bob',
      songIndex: 0,
      keyShift: '+1',
      useQuickNote: '1st time',
    })
    if (!s2.ok) {
      runner.recordFinding({
        severity: 'high',
        category: 'flow.submit_failed',
        actor: 'singer-guest-1',
        message: `Bob song submission failed with HTTP ${s2.status}`,
      })
    }
    assert.equal(s2.payload?.key_change, 1, 'Singer-selected pitch is persisted in the request')

    await new Promise((r) => setTimeout(r, 1200))
    const s3 = await singerSubmitSong(singerGuest2, {
      searchQuery: 'Africa',
      singerName: 'Charlie',
      songIndex: 0,
      note: 'Crowd favorite!',
    })
    if (!s3.ok) {
      runner.recordFinding({
        severity: 'high',
        category: 'flow.submit_failed',
        actor: 'singer-guest-2',
        message: `Charlie song submission failed with HTTP ${s3.status}`,
      })
    }

    // Wait for Host queue poll to pick up incoming requests
    await waitForPollingSync(6800)
    await hostSelectTab(host, 'staging')

    // Open queue modal on Alice to inspect how pending status appears on mobile
    await singerOpenQueueModal(singerAuth).catch((err) => {
      runner.recordFinding({
        severity: 'medium',
        category: 'ux.queue_modal',
        actor: 'singer-auth',
        message: `Could not open Singer Queue modal: ${err.message}`,
      })
    })

    await runner.snap(
      'requests-in-staging',
      'Requests arrive in the Host Staging Inbox',
      'All three requests appear in Staging for Trent to review while Alice checks her pending request status in the Queue drawer.',
      ['host', 'singer-auth', 'singer-guest-1', 'singer-guest-2']
    )

    await singerCloseQueueModal(singerAuth)

    // 5. Host triages Staging: Accept Alice & Bob, Decline Charlie with reason
    const s1Label = s1.prefilledName || 'Alice'
    await hostActionOnSingerCard(host, s1Label, 'Accept')
    await hostActionOnSingerCard(host, 'Bob', 'Accept')
    await hostDeclineSingerCard(host, 'Charlie', 'Already sung recently — pick another!', {
      onFilled: () => runner.snap(
        'decline-reason',
        'Declining a request with feedback for the singer',
        'Trent enters a clear decline reason so Charlie sees why his request was skipped.',
        ['host']
      ),
    })

    await hostSelectTab(host, 'active')
    await waitForPollingSync(6800)

    // Open queue modal on declined guest singer to see what feedback they get
    await singerOpenQueueModal(singerGuest2).catch(() => {})

    await runner.snap(
      'after-triage',
      'Trent accepts Alice and Bob, and declines Charlie',
      'Alice and Bob move into the Active Queue and onto the Stage TV while Charlie sees the decline note on his phone.',
      ['host', 'stage', 'singer-auth', 'singer-guest-1', 'singer-guest-2']
    )

    await singerCloseQueueModal(singerGuest2)

    // 6. Host calls Alice to stage
    await hostActionOnSingerCard(host, s1Label, 'Call to Stage')
    await waitForPollingSync(6800)

    await runner.snap(
      'called-to-stage',
      'Alice is called to stage and Bob is On Deck',
      'Alice gets an ON STAGE banner, Bob sees he is On Deck (#2 in line), and the Stage TV highlights Alice.',
      ['host', 'stage', 'singer-auth', 'singer-guest-1']
    )

    // 7. Host broadcasts announcement
    await hostBroadcastAnnouncement(host, 'Last call for karaoke requests in 15 minutes!', {
      onFilled: () => runner.snap(
        'announcement-drafted',
        'Drafting a room-wide shout-out',
        'Trent writes a last-call announcement in the Shout Out modal before broadcasting it.',
        ['host']
      ),
    })
    await waitForPollingSync(6800)

    await runner.snap(
      'announcement-live',
      'Broadcasting a live announcement across all screens',
      'The shout-out banner appears simultaneously on the Stage TV and every singer\'s phone.',
      ['host', 'stage', 'singer-auth', 'singer-guest-1']
    )

    // 8. Host pauses the show
    await hostTogglePause(host, 'pause')
    await waitForPollingSync(6800)

    await runner.snap(
      'show-paused',
      'Pausing incoming song requests',
      'Trent pauses new requests near last call; singers can still browse the catalog while request buttons show the paused state.',
      ['host', 'stage', 'singer-guest-1', 'singer-guest-2']
    )

    // 9. Host resumes, marks Alice Done, calls Bob to stage
    await hostTogglePause(host, 'resume')
    await hostActionOnSingerCard(host, s1Label, 'Done')
    await hostActionOnSingerCard(host, 'Bob', 'Call to Stage')
    await waitForPollingSync(6800)

    await runner.snap(
      'rotation-advanced',
      'Completing Alice\'s turn and calling Bob to stage',
      'Trent resumes the show, marks Alice Done, and calls Bob to the stage; all screens advance together.',
      ['host', 'stage', 'singer-auth', 'singer-guest-1']
    )

    // Check History tab on Host
    await hostSelectTab(host, 'history')
    await runner.snap(
      'host-history',
      'Reviewing completed and declined songs in History',
      'The History tab logs Alice\'s completed performance alongside Charlie\'s declined request.',
      ['host']
    )

    // 10. Host ends the show
    await hostEndShowViaUI(host, { onConfirm: async (confirmation) => {
      const confirm = confirmation.getByRole('button', { name: 'End show', exact: true })
      const close = confirmation.getByRole('button', { name: 'Close', exact: true })
      await confirmation.dispatchEvent('keydown', { key: 'Escape', isComposing: true, bubbles: true })
      assert.equal(await confirmation.isVisible(), true, 'Escape during composition keeps the sheet open')
      await close.focus()
      await host.page.keyboard.press('Shift+Tab')
      assert.equal(await confirm.evaluate(button => button === document.activeElement), true)
      await host.page.keyboard.press('Tab')
      assert.equal(await close.evaluate(button => button === document.activeElement), true)
      await runner.snap(
        'end-show-confirmation',
        'Confirming before closing the show',
        'Ending a show opens a confirmation dialog so a host never closes the queue by accident.',
        ['host']
      )
      await confirmation.getByRole('button', { name: 'Cancel' }).click()
      await confirmation.waitFor({ state: 'hidden' })
      const endButton = host.page.locator('[aria-labelledby="settings-modal-title"]')
        .getByRole('button', { name: 'End Show', exact: true })
      await endButton.evaluate((button) => {
        if (document.activeElement !== button) throw new Error('Cancel should restore focus to End Show')
      })
      await endButton.click()
      await confirmation.waitFor()

      const endUrl = new RegExp(`/events/${createdEvent.eventId}$`)
      const clearExpectedFailure = runner.expectFailure({
        actor: 'host', method: 'PATCH', status: 503, url: endUrl,
        alert: /Could not end the show|Failed to update show status/i,
      })
      const failEnd = async (route) => {
        const request = route.request()
        if (request.method() === 'PATCH' && request.postDataJSON()?.status === 'ended') {
          await route.fulfill({ status: 503, json: { error: 'temporarily_unavailable' } })
        } else {
          await route.continue()
        }
      }
      await host.page.route(endUrl, failEnd)
      try {
        await confirm.click()
        await confirmation.getByRole('alert').filter({ hasText: 'Could not end the show. Try again.' }).waitFor()
        assert.equal(await confirm.isEnabled(), true, 'The failed update leaves confirmation open and retryable')
      } finally {
        await host.page.unroute(endUrl, failEnd)
        clearExpectedFailure()
      }
    } })
    await waitForPollingSync(6800)

    await runner.snap(
      'show-ended',
      'Closing the show for the night',
      'Once confirmed, the host dashboard, Stage TV, and singer phones all transition to the ended state.',
      ['host', 'stage', 'singer-auth', 'singer-guest-1']
    )
  } finally {
    if (createdEvent?.eventId && !keepEvent) {
      console.log(`\nCleaning up temporary test event ${createdEvent.eventId}...`)
      await hostDeleteEventViaApi(host, createdEvent.eventId, Array.from(runner.actors.values()))
    }
  }
}
