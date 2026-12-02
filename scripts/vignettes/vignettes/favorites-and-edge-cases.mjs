/**
 * Scene: a singer's favorites follow them across devices while guests write in and cancel requests.
 *
 * User stories
 * - As a signed-in singer, I want to star songs during a show so that I can find them next time.
 * - As a signed-in singer, I want my favorites on a second device and on my Favorites page so that they follow my account.
 * - As a singer on a shared device, I want signing out to clear my favorites so that the next person can't see them.
 * - As a guest singer, I want to open a song's request sheet, and to write in a song the book lacks, so that I can ask for it anyway.
 * - As a guest singer, I want to cancel my own request so that I can change my mind.
 * - As a host, I want to see write-ins and cancellations in my queue so that I stay in sync.
 *
 * Users: the bootstrapped vignette host and singer plus anonymous guests; the show is deleted at the end.
 */
import { DEFAULT_VENUE, makeCast } from '../lib/cast.mjs'
import {
  createShowViaUI,
  ensureHostLoggedIn,
  hostDeleteEventViaApi,
  hostSelectTab,
  loginWithPassword,
  logoutViaUI,
  singerCancelOwnRequest,
  singerCloseQueueModal,
  singerCloseRequestSheet,
  singerFavoriteSong,
  singerJoinShow,
  singerOpenQueueModal,
  singerOpenRequestSheet,
  singerSubmitWriteInSong,
  waitForPollingSync,
} from '../lib/micup.mjs'

export const name = 'favorites-and-edge-cases'
export const description =
  'Validates cross-device account-synced favorites, shared-device logout isolation, custom write-in requests, and singer self-cancellation.'
export const meta = {
  title: 'Cross-Device Favorites, Custom Write-Ins & Self-Cancellation',
  category: 'Singer Features',
  order: 9,
  audience: 'Singers & Hosts',
  docsSection: 'singers',
  summary:
    'See how Alice stars a song on her phone and sees it sync to a second device and her Favorites page, how signing out clears shared-device storage, and how Bob submits and cancels a custom write-in.',
  cast: makeCast([
    'trent',
    { key: 'alice', role: 'Signed-In Singer (2 Devices)', description: 'Stars a favorite on her phone, checks her second device, and signs out cleanly.' },
    { key: 'bob', role: 'Guest Singer', description: 'Submits a custom write-in for an unlisted song and later cancels it from his Queue drawer.' },
  ]),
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

  if (!singerAuthEmail || !singerAuthPassword) {
    throw new Error('Cross-device favorites requires SINGER_AUTH_EMAIL and SINGER_AUTH_PASSWORD or saved bot credentials.')
  }

  const host = await runner.addActor('host', {
    label: 'Trent · Host Desk',
    role: 'host',
    authenticated: true,
    storageStatePath: hostStorageState,
  })

  const singerAuthA = await runner.addActor('singer-auth-a', {
    label: 'Alice · Phone',
    role: 'mobile',
    authenticated: Boolean(singerAuthStorageState || (singerAuthEmail && singerAuthPassword)),
    storageStatePath: singerAuthStorageState,
  })

  // Device B starts as a brand-new isolated context with empty storage to test cross-device sync
  const singerAuthB = await runner.addActor('singer-auth-b', {
    label: 'Alice · Second Device',
    role: 'mobile',
    authenticated: false,
  })

  const singerGuest = await runner.addActor('singer-guest', {
    label: 'Bob · Phone',
    role: 'mobile',
    authenticated: false,
  })

  let createdEvent = null

  try {
    // 1. Authenticate Host and Device A
    await ensureHostLoggedIn(host, { email: hostEmail, password: hostPassword })

    if (singerAuthEmail && singerAuthPassword) {
      await loginWithPassword(singerAuthA, {
        email: singerAuthEmail,
        password: singerAuthPassword,
        returnTo: '/',
      })
    } else if (!singerAuthStorageState) {
      runner.recordFinding({
        severity: 'info',
        category: 'config.singer_auth_missing',
        actor: 'singer-auth-a',
        message:
          'No SINGER_AUTH_EMAIL/PASSWORD or storageState provided; cross-device sync check requires credentials.',
      })
    }

    // 2. Host creates show with write-ins allowed and manual staging approval
    createdEvent = await createShowViaUI(host, {
      venueName: DEFAULT_VENUE,
      showTitle: 'Saturday Request Night',
      songbookName,
      autoAccept: false,
      allowWriteIns: true,
    })

    await runner.snap(
      'show-created-with-write-ins',
      'Trent enables Write-In requests for the show',
      `Saturday Request Night (${createdEvent.joinCode}) opens with custom write-in requests enabled so singers can ask for unlisted songs.`,
      ['host']
    )

    // 3. Alice (Device A) joins show and favorites a song from the catalog
    await singerJoinShow(singerAuthA, createdEvent.joinCode)

    // 3a. Open the request sheet for the first catalog song and capture it, then close without submitting
    const requestSheet = await singerOpenRequestSheet(singerAuthA, 0)
    await runner.snap(
      'request-sheet-open',
      'Alice opens the song request sheet',
      'Tapping Request opens the bottom sheet with singer name, pitch transposition buttons, quick notes, and submission action.',
      ['singer-auth-a']
    )
    if (!(await requestSheet.locator('button[type="submit"]').first().isVisible().catch(() => false))) {
      runner.recordFinding({
        severity: 'medium',
        category: 'ui.request_sheet_submit_missing',
        actor: 'singer-auth-a',
        message: 'Request sheet opened but its submit button was not visible.',
      })
    }
    await singerCloseRequestSheet(singerAuthA)

    // Set up listener for PUT /api/v1/auth/favorites before clicking favorite toggle
    let putFavoritesPromise = null
    const favorited = await singerFavoriteSong(singerAuthA, 0, {
      beforeToggle: () => {
        putFavoritesPromise = singerAuthA.page
          .waitForResponse(
            (res) => res.url().includes('/api/v1/auth/favorites') && res.request().method() === 'PUT',
            { timeout: 10000 }
          )
          .catch(() => null)
      },
    })

    // Wait for the debounced PUT to complete and verify 200 OK
    if (putFavoritesPromise) {
      const putResponse = await putFavoritesPromise
      if (!putResponse) {
        runner.recordFinding({
          severity: 'high',
          category: 'sync.favorites_put_timeout',
          actor: 'singer-auth-a',
          message: 'PUT /api/v1/auth/favorites did not fire within 10 seconds of favoriting a song.',
        })
      } else if (!putResponse.ok()) {
        runner.recordFinding({
          severity: 'high',
          category: 'sync.favorites_put_failed',
          actor: 'singer-auth-a',
          message: `PUT /api/v1/auth/favorites failed with status ${putResponse.status()}.`,
        })
      }
    } else {
      runner.recordFinding({
        severity: 'info',
        category: 'sync.favorites_already_saved',
        actor: 'singer-auth-a',
        message: `Every checked catalog track was already saved; verified "${favorited.title}" on the isolated device without toggling it.`,
      })
    }

    // Verify localStorage has at least 1 song
    const localFavSongs = await singerAuthA.page.evaluate(() => {
      try {
        return JSON.parse(localStorage.getItem('micup_singer_favorites') || '[]')
      } catch {
        return []
      }
    })
    if (!Array.isArray(localFavSongs) || localFavSongs.length === 0) {
      runner.recordFinding({
        severity: 'high',
        category: 'storage.favorites_empty',
        actor: 'singer-auth-a',
        message: 'localStorage micup_singer_favorites was empty after favoriting track.',
      })
    }

    await runner.snap(
      'singer-device-a-favorites',
      'Alice stars a favorite song on her phone',
      favorited.alreadyFavorite
        ? `Alice already has "${favorited.title}" saved to her favorites.`
        : `Alice stars "${favorited.title}" on her phone, saving it locally and syncing it to her account.`,
      ['host', 'singer-auth-a']
    )

    // 4. Singer 1 signs into Device B (fresh context) and verifies favorite sync
    if (singerAuthEmail && singerAuthPassword) {
      await loginWithPassword(singerAuthB, {
        email: singerAuthEmail,
        password: singerAuthPassword,
        returnTo: `/e/${encodeURIComponent(createdEvent.joinCode)}`,
      })
      await singerJoinShow(singerAuthB, createdEvent.joinCode)

      // Switch to Favorites tab
      const favTab = singerAuthB.page.locator('button').filter({ hasText: /★ Favorites/i }).first()
      await favTab.waitFor({ state: 'visible', timeout: 10000 })
      await favTab.click()

      // Assertions on Device B:
      // 1. Synced song title is actually visible in the DOM
      if (favorited?.title) {
        const songInFavorites = singerAuthB.page.locator(`text="${favorited.title}"`).first()
        try {
          await songInFavorites.waitFor({ state: 'visible', timeout: 10000 })
        } catch {
          runner.recordFinding({
            severity: 'high',
            category: 'sync.favorites_track_missing',
            actor: 'singer-auth-b',
            message: `Favorited song "${favorited.title}" was not visible in Device B Favorites view within 10s.`,
          })
        }
      } else {
        const favTrackCard = singerAuthB.page.locator('button[title*="Remove from favorites" i]').first()
        try {
          await favTrackCard.waitFor({ state: 'visible', timeout: 10000 })
        } catch {
          runner.recordFinding({
            severity: 'high',
            category: 'sync.favorites_not_rendered',
            actor: 'singer-auth-b',
            message: 'No favorited tracks were rendered in Device B Favorites view within 10s.',
          })
        }
      }

      // 2. "Your Repertoire is Empty" is NOT shown
      const emptyNotice = singerAuthB.page.locator('text="Your Repertoire is Empty"')
      if ((await emptyNotice.count()) > 0 && (await emptyNotice.isVisible())) {
        runner.recordFinding({
          severity: 'high',
          category: 'sync.favorites_empty_on_device_b',
          actor: 'singer-auth-b',
          message: 'Device B showed "Your Repertoire is Empty" despite account-synced favorites.',
        })
      }

      await runner.snap(
        'device-b-cross-device-sync',
        'Favorites sync automatically to Alice\'s second device',
        `Signing into a fresh browser on a second device loads "${favorited?.title || 'her saved track'}" straight from Alice's account.`,
        ['singer-auth-a', 'singer-auth-b']
      )
    }

    // 4a. Device B opens the Favorites page to see the saved repertoire outside the show
    if (singerAuthB.authenticated && favorited?.title) {
      await singerAuthB.page.goto('/favorites', { waitUntil: 'domcontentloaded' })
      await singerAuthB.page.locator('#favorites-songs-heading').waitFor({ timeout: 15000 })
      await singerAuthB.page.getByText(favorited.title).first().waitFor({ timeout: 15000 })
      await runner.snap(
        'favorites-page',
        'Viewing saved repertoire on the Favorites page',
        `Alice can also review her starred songs—including "${favorited.title}"—at /favorites even when no show is open.`,
        ['singer-auth-b']
      )
    }

    // 5. Alice logs out on Device A — shared-device isolation clears local favorites
    if (singerAuthA.authenticated) {
      await logoutViaUI(singerAuthA)
      // Check that local storage favorites were purged
      const remainingFavs = await singerAuthA.page.evaluate(() => {
        try {
          return JSON.parse(localStorage.getItem('micup_singer_favorites') || '[]')
        } catch {
          return []
        }
      })
      if (remainingFavs.length > 0) {
        runner.recordFinding({
          severity: 'high',
          category: 'privacy.favorites_leak',
          actor: 'singer-auth-a',
          message: 'Local favorites were not cleared on logout; shared device data leaked.',
        })
      }

      await runner.snap(
        'device-a-logout-isolation',
        'Signing out clears saved favorites from the device',
        'Signing out on a shared phone wipes local favorites so the next singer starts with a clean slate.',
        ['singer-auth-a']
      )
    }

    // 6. Guest Singer joins and submits a custom write-in request
    await singerJoinShow(singerGuest, createdEvent.joinCode)
    const writeInResult = await singerSubmitWriteInSong(singerGuest, {
      searchQuery: 'Ziggy Stardust Unplugged',
      songTitle: 'Ziggy Stardust (Acoustic)',
      artistName: 'David Bowie',
      singerName: 'Bob',
      note: 'Acoustic version if you have it!',
    })

    if (!writeInResult.ok) {
      runner.recordFinding({
        severity: 'high',
        category: 'flow.write_in_failed',
        actor: 'singer-guest',
        message: `Custom write-in submission failed with HTTP ${writeInResult.status}`,
      })
    }

    await runner.snap(
      'custom-write-in-submitted',
      'Bob submits a custom Write-In request',
      'When a song is missing from the catalog, Bob clicks Request as Write-In and fills in the title, artist, and his name.',
      ['singer-guest']
    )

    // 7. Host inspects Staging Inbox to verify Write-In card
    await waitForPollingSync(6800)
    await hostSelectTab(host, 'staging')

    await runner.snap(
      'host-sees-write-in',
      'Trent spots Bob\'s Write-In in the Staging Inbox',
      'Custom write-ins arrive in Staging clearly tagged with a Write-In badge and quick search link.',
      ['host', 'singer-guest']
    )

    // 8. Guest Singer opens Queue modal and cancels their pending request
    await singerCancelOwnRequest(singerGuest)
    await singerCloseQueueModal(singerGuest)

    await runner.snap(
      'singer-self-cancellation',
      'Bob cancels his own pending request',
      'Singers can change their mind anytime before singing by opening the Queue drawer and clicking Cancel.',
      ['singer-guest']
    )

    // 9. Host verifies request is removed from Staging and logged in History
    await waitForPollingSync(6800)
    await hostSelectTab(host, 'history')
    try {
      await host.page.getByText('Ziggy Stardust (Acoustic)').first().waitFor({ state: 'visible', timeout: 10000 })
    } catch {
      runner.recordFinding({
        severity: 'high',
        category: 'flow.cancelled_missing_from_history',
        actor: 'host',
        message: 'Singer-cancelled write-in did not appear in host History.',
      })
    }

    await runner.snap(
      'host-verified-cancellation',
      'Cancelled requests clear from Staging and appear in History',
      'Trent\'s Staging Inbox stays tidy and the History tab records that Bob cancelled his request.',
      ['host']
    )
  } finally {
    if (createdEvent?.eventId && !keepEvent) {
      console.log(`\nCleaning up temporary test event ${createdEvent.eventId}...`)
      await hostDeleteEventViaApi(host, createdEvent.eventId, Array.from(runner.actors.values()))
    }
  }
}
