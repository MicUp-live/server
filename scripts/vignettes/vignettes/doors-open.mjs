/**
 * Scene: doors open at the bar. The host launches the night, the TV and the
 * venue tablet come up, and the first singers find their way in two different
 * ways before the host tidies up a request.
 *
 * User stories
 * - As a host, I want to publish tonight's songbook so that people can browse it from a shared link.
 * - As a host, I want to start a show straight from that songbook so that tonight's songs are already picked.
 * - As a host, I want the stage TV and the venue kiosk to open straight from the show so that the room is ready
 *   before anyone sings.
 * - As a host setting up the TV, I want a big QR code on demand so that people at the back can scan it.
 * - As a guest singer, I want to type the show code on the landing page and land in tonight's songbook so that I
 *   don't need an app.
 * - As a guest singer, I want to browse by artist so that I can find something I know.
 * - As a guest singer, I want to choose which version of a song I get when the host has several so that the track suits me.
 * - As a guest singer who was sent the songbook link, I want to enter the show code from the book so that I can
 *   join the live show.
 * - As a guest singer, I want to change my screen name from my queue so that the host calls the right name.
 * - As a host, I want to fix a request's details so that the TV and the singer see the correction.
 *
 * Users: the bootstrapped vignette host plus anonymous guests; the show and its songbook are deleted at the end.
 */
import assert from 'node:assert/strict'
import { DEFAULT_SHOW_TITLE, DEFAULT_VENUE, makeCast } from '../lib/cast.mjs'
import {
  createShowViaUI,
  createSongbookViaUI,
  ensureHostLoggedIn,
  hostDeleteEventViaApi,
  hostDeleteSongbookViaApi,
  hostSelectTab,
  singerCloseQueueModal,
  singerCloseRequestSheet,
  singerOpenQueueModal,
  singerOpenRequestSheet,
  singerSubmitSong,
  waitForPollingSync,
} from '../lib/micup.mjs'

export const name = 'doors-open'
export const description =
  'Publishing a songbook, the stage TV by event id with its big QR, kiosk by event id, joining from the landing page and from a songbook link, browsing by artist, renaming yourself, and a host editing a request.'
export const meta = {
  title: 'Opening Night: Publishing a Songbook & Welcoming Singers',
  category: 'Getting Started',
  order: 2,
  audience: 'Hosts & Singers',
  docsSection: 'quickstart',
  summary:
    'KJ Trent stocks and publishes a songbook, launches the show straight from the book, sets up the TV and venue kiosk, and welcomes Alice and Bob through two different join paths.',
  cast: makeCast([
    'trent',
    { key: 'alice', role: 'Walk-In Singer', description: 'Enters the show code on the home page, browses by artist, and picks a disc version.' },
    { key: 'bob', role: 'Songbook Link Singer', description: 'Opens the shared songbook URL, enters the show code, and updates his screen name.' },
  ]),
}

async function waitForCatalog(page) {
  await page.locator('input[placeholder*="anthem" i], input[placeholder*="Filter" i]').first().waitFor({ timeout: 20000 })
  await page.waitForTimeout(800)
}

export async function run(runner, config) {
  const host = await runner.addActor('host', {
    label: 'Trent · Host Desk',
    role: 'host',
    authenticated: true,
    storageStatePath: config.hostStorageState,
  })
  const stage = await runner.addActor('stage', { label: 'Stage TV', role: 'stage' })
  const kiosk = await runner.addActor('kiosk', { label: 'Venue Kiosk', role: 'host' })
  const walkIn = await runner.addActor('walk-in', { label: 'Alice · Walk-In Phone', role: 'mobile' })
  const linked = await runner.addActor('linked', { label: 'Bob · Songbook Link Phone', role: 'mobile' })
  let show = null
  let book = null
  const bookName = `Opening Night Songbook (${Date.now().toString(36).slice(-4)})`

  try {
    await ensureHostLoggedIn(host, { email: config.hostEmail, password: config.hostPassword })

    // 0. The host stocks and publishes tonight's book so the link works for guests
    book = await createSongbookViaUI(host, bookName)
    const bookCard = host.page.locator('.kj-songbook-card').filter({ hasText: bookName })
    await bookCard.getByRole('button', { name: 'Manage Songs' }).click()
    await host.page.getByText('No songs in this songbook yet.').waitFor()
    const tracks = [
      ['Toto', 'Africa', 'SC8100-01'],
      ['Toto', 'Africa', 'ZM-2042'],
      ['Dolly Parton', 'Jolene', ''],
      ['Queen', 'Bohemian Rhapsody', ''],
    ]
    for (const [artist, title, disc] of tracks) {
      const artistInput = host.page.getByPlaceholder('Artist * (e.g. Queen)')
      if (!(await artistInput.isVisible())) {
        await host.page.locator('summary.kj-add-song-summary').click()
        await artistInput.waitFor()
      }
      await host.page.waitForFunction(() => !document.querySelector('input[placeholder="Artist * (e.g. Queen)"]')?.value)
      await artistInput.fill(artist)
      await host.page.getByPlaceholder('Title * (e.g. Bohemian Rhapsody)').fill(title)
      await host.page.getByPlaceholder('Disc / Code (e.g. SC8100-01)').fill(disc)
      const added = host.page.waitForResponse(
        (res) => res.url().endsWith(`/songbooks/${book.id}/songs`) && res.request().method() === 'POST'
      )
      await host.page.getByRole('button', { name: /\+ Add Song/ }).click()
      assert.ok((await added).ok(), `Added ${title}`)
      const songCard = host.page.locator('.kj-sm-song-card').filter({ hasText: title }).filter({ hasText: disc || title })
      await songCard.first().waitFor({ timeout: 10000 })
      assert.equal(await songCard.count(), 1, `"${title}" appears once without reopening Manage Songs`)
    }
    await host.page.getByRole('button', { name: '← Back' }).click()
    await bookCard.getByRole('button', { name: `More actions for ${bookName}` }).click()
    await host.page.getByRole('button', { name: 'Publish Songbook' }).click()
    await bookCard.getByText('● Public').waitFor()
    await runner.snap(
      'book-published',
      'Trent stocks and publishes tonight\'s songbook',
      'Trent adds three songs (with Africa available on two different discs) and publishes the songbook so its share link is open to guests.',
      ['host']
    )

    // Start the show straight from the songbook card; launching hands off to the live queue.
    await bookCard.getByRole('button', { name: /Start Show/ }).click()
    show = await createShowViaUI(host, {
      venueName: DEFAULT_VENUE,
      showTitle: DEFAULT_SHOW_TITLE,
      songbookName: bookName,
      autoAccept: true,
      onFilled: async () => {
        // Let the "Song added" toasts expire so they don't cover the form header.
        await host.page.waitForFunction(() => !document.querySelector('.ui-toast'), null, { timeout: 8000 }).catch(() => {})
        await runner.snap(
        'show-setup',
        'Starting a show straight from the songbook',
        'Clicking Start Show on a songbook card pre-selects that catalog in the New Show dialog.',
        ['host']
        )
      },
    })
    assert.equal(show.songbookId, book.id, 'The show uses tonight\'s book')
    await host.page.waitForURL((url) => url.pathname === '/kj/queue' && url.searchParams.get('id') === show.eventId, { timeout: 15000 })

    // 1. The TV and the kiosk come up from the show's event id
    await stage.page.goto(`/stage/${encodeURIComponent(show.eventId)}`, { waitUntil: 'domcontentloaded' })
    await stage.page.locator('[data-testid="stage-now"][data-state="empty"]').waitFor({ timeout: 20000 })
    await kiosk.page.goto(`/kiosk/event/${encodeURIComponent(show.eventId)}`, { waitUntil: 'domcontentloaded' })
    await kiosk.page.getByPlaceholder('Search by Song Title or Artist...').waitFor({ timeout: 20000 })
    await runner.snap(
      'room-ready',
      'The venue room is ready before the first singer',
      'Trent\'s live queue is open, the Stage TV displays the join QR code, and the walk-up tablet kiosk is ready for searches.',
      ['host', 'stage', 'kiosk']
    )

    await stage.page.keyboard.press('q')
    const bigQr = stage.page.locator('[aria-labelledby="qr-modal-title"]')
    await bigQr.waitFor({ timeout: 5000 })
    await runner.snap(
      'stage-big-qr',
      'Popping up the full-screen join QR on the Stage TV',
      'Pressing Q on the Stage TV opens an enlarged QR code so patrons across the room can scan in easily.',
      ['stage']
    )
    await stage.page.keyboard.press('q')
    await bigQr.waitFor({ state: 'hidden', timeout: 5000 })

    // 2. A walk-in types the code on the landing page and browses by artist
    await walkIn.page.goto('/', { waitUntil: 'domcontentloaded' })
    const entry = walkIn.page.getByTestId('home-entry-card')
    await entry.getByPlaceholder('Show code or link').fill(show.joinCode)
    await entry.locator('button[type="submit"]').click()
    await walkIn.page.waitForURL(/\/e\//, { timeout: 15000 })
    await waitForCatalog(walkIn.page)
    await walkIn.page.getByRole('button', { name: /By Artist/i }).first().click()
    await walkIn.page.waitForTimeout(600)
    await runner.snap(
      'browse-by-artist',
      'Alice joins by show code and browses by artist',
      'Entering the show code on the home page opens the live catalog; switching to By Artist groups songs under each performer.',
      ['walk-in']
    )
    await walkIn.page.getByRole('button', { name: /^Songs/i }).first().click()
    await walkIn.page.waitForTimeout(400)
    const sheet = await singerOpenRequestSheet(walkIn, 0)
    await sheet.getByRole('button', { name: /available\)/ }).click()
    const zmVersion = sheet.locator('label').filter({ hasText: 'ZM-2042' })
    await zmVersion.scrollIntoViewIfNeeded()
    await zmVersion.click()
    await sheet.getByRole('button', { name: /^.?\s*Version: .*\(2 available\)/ }).waitFor({ timeout: 5000 })
    await walkIn.page.waitForTimeout(300)
    await runner.snap(
      'pick-a-version',
      'Alice chooses which disc version of Africa to sing',
      'Multiple tracks of the same song collapse into one catalog row with a version picker inside the request sheet.',
      ['walk-in']
    )
    await singerCloseRequestSheet(walkIn)
    const walkInRequest = await singerSubmitSong(walkIn, { singerName: 'Alice', songIndex: 0 })
    assert.ok(walkInRequest.ok, `Walk-in request accepted (${walkInRequest.status})`)

    // 3. A guest with the songbook link enters the show code from the book
    assert.ok(book.public_id, 'The new songbook has a public id for its share link')
    await linked.page.goto(`/book/${encodeURIComponent(book.slug || book.public_id)}`, { waitUntil: 'domcontentloaded' })
    await waitForCatalog(linked.page)
    await linked.page.getByRole('button', { name: 'Enter Show Code' }).click()
    const joinDialog = linked.page.locator('[aria-labelledby="join-show-title"]')
    await joinDialog.waitFor()
    await joinDialog.locator('input').first().fill(show.joinCode)
    await runner.snap(
      'join-from-songbook',
      'Bob connects a shared songbook to tonight\'s live show',
      'Opening the songbook share link lets Bob browse anytime, and Enter Show Code attaches his phone to the active show.',
      ['linked']
    )
    await joinDialog.locator('button[type="submit"]').click()
    await joinDialog.waitFor({ state: 'hidden', timeout: 15000 })
    // The book page attaches the show in place: the header now shows the live queue button.
    await linked.page.getByTestId('singer-queue-button').waitFor({ timeout: 15000 })
    await linked.page.waitForTimeout(600)
    const linkedRequest = await singerSubmitSong(linked, { singerName: 'Bob', songIndex: 1 })
    assert.ok(linkedRequest.ok, `Linked guest request accepted (${linkedRequest.status})`)

    // 4. The linked guest fixes their screen name from the queue
    await singerOpenQueueModal(linked)
    const queueModal = linked.page.locator('[aria-labelledby="singer-queue-title"]')
    await queueModal.getByRole('button', { name: 'Change name' }).first().click()
    const nameDialog = linked.page.locator('[aria-labelledby="screen-name-modal-title"]')
    await nameDialog.waitFor()
    await nameDialog.getByPlaceholder(/Rockin Sarah/).fill('Bobby B')
    await runner.snap(
      'change-screen-name',
      'Bob updates his screen name from the Queue drawer',
      'Clicking Change name in the Queue drawer opens a dialog so the host calls the right stage name.',
      ['linked']
    )
    await nameDialog.locator('button[type="submit"]').click()
    await nameDialog.waitFor({ state: 'hidden', timeout: 10000 })
    await singerCloseQueueModal(linked)

    // 5. The host fixes the walk-in's request details
    await hostSelectTab(host, 'active')
    const card = host.page.locator('.kj-request-card, .card').filter({ hasText: 'Alice' }).first()
    await card.waitFor({ timeout: 15000 })
    await card.getByRole('button', { name: 'More actions for Alice' }).click()
    await host.page.locator('.kj-action-item').filter({ hasText: 'Edit request details' }).first().click()
    const editDialog = host.page.locator('[aria-labelledby="edit-request-modal-title"]')
    await editDialog.waitFor()
    await editDialog.getByPlaceholder('Enter singer name...').fill('Alice M.')
    await runner.snap(
      'host-edits-request',
      'Trent edits a singer\'s request details',
      'From the request card menu, Edit request details lets the host fix the singer name, song, artist, or notes.',
      ['host']
    )
    const patch = host.page.waitForResponse(
      (res) => res.url().includes('/requests/') && ['PATCH', 'PUT'].includes(res.request().method()),
      { timeout: 15000 }
    )
    await editDialog.getByRole('button', { name: 'Save Changes' }).click()
    assert.ok((await patch).ok(), 'Request edit saved')
    await editDialog.waitFor({ state: 'hidden', timeout: 10000 })
    await waitForPollingSync()
    await stage.page.getByText('Alice M.').first().waitFor({ timeout: 15000 })
    await runner.snap(
      'edited-request-everywhere',
      'The edited request updates across the host queue and Stage TV',
      'Alice M. replaces Alice on Trent\'s queue board and the venue Stage TV.',
      ['host', 'stage', 'walk-in']
    )
  } finally {
    if (show?.eventId) await hostDeleteEventViaApi(host, show.eventId, [stage, kiosk, walkIn, linked])
    if (book?.id) await hostDeleteSongbookViaApi(host, book.id)
  }
}
