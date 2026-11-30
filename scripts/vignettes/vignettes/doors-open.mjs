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

async function waitForCatalog(page) {
  await page.locator('input[placeholder*="anthem" i], input[placeholder*="Filter" i]').first().waitFor({ timeout: 20000 })
  await page.waitForTimeout(800)
}

export async function run(runner, config) {
  const host = await runner.addActor('host', {
    label: 'Host (KJ Desktop)',
    role: 'host',
    authenticated: true,
    storageStatePath: config.hostStorageState,
  })
  const stage = await runner.addActor('stage', { label: 'Stage TV (by event id)', role: 'stage' })
  const kiosk = await runner.addActor('kiosk', { label: 'Venue Kiosk (by event id)', role: 'host' })
  const walkIn = await runner.addActor('walk-in', { label: 'Guest: types the code on the landing page', role: 'mobile' })
  const linked = await runner.addActor('linked', { label: 'Guest: opens the songbook link', role: 'mobile' })
  let show = null
  let book = null
  const bookName = `Vignette Doors Book ${Date.now()}`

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
      const songCard = host.page.locator('.kj-sm-song-card').filter({ hasText: title }).filter({ hasText: disc || title }).first()
      const shown = await songCard.waitFor({ timeout: 10000 }).then(() => true, () => false)
      if (!shown) {
        // Known race: a catalog publish can land between the add and the list reload, so the new
        // song is missing until Manage Songs is reopened. Record it and carry on.
        runner.recordFinding({
          severity: 'info',
          category: 'catalog.added_song_lagged',
          actor: 'host',
          message: `"${title}" was saved but missing from Manage Songs until it was reopened`,
        })
        let reopened = false
        for (let attempt = 0; attempt < 4 && !reopened; attempt++) {
          await host.page.waitForTimeout(2500)
          await host.page.getByRole('button', { name: '← Back' }).click()
          await bookCard.getByRole('button', { name: 'Manage Songs' }).click()
          reopened = await songCard.waitFor({ timeout: 4000 }).then(() => true, () => false)
          await host.page.waitForTimeout(500)
        }
        assert.ok(reopened, `"${title}" shows in Manage Songs after reopening`)
      }
    }
    await host.page.getByRole('button', { name: '← Back' }).click()
    await bookCard.getByRole('button', { name: `More actions for ${bookName}` }).click()
    await host.page.getByRole('button', { name: 'Publish Songbook' }).click()
    await bookCard.getByText('● Public').waitFor()
    await runner.snap(
      'book-published',
      'The host publishes tonight\'s songbook',
      'Manage Songs is stocked with three songs (Africa on two discs) and the book is published, so its link opens for guests.',
      ['host']
    )

    // Start the show straight from the songbook card; launching hands off to the live queue.
    await bookCard.getByRole('button', { name: /Start Show/ }).click()
    show = await createShowViaUI(host, {
      venueName: 'Vignette Doors Open',
      songbookName: bookName,
      autoAccept: true,
      onFilled: async () => {
        // Let the "Song added" toasts expire so they don't cover the form header.
        await host.page.waitForFunction(() => !document.querySelector('.ui-toast'), null, { timeout: 8000 }).catch(() => {})
        await runner.snap(
        'show-setup',
        'The host sets up tonight\'s show',
        'Start Show on the book card opens the New Show form with tonight\'s book; venue and auto-accept are filled in, just before launch.',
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
      'The room is ready before the first singer',
      'Host queue is empty; the TV (/stage/<event id>) shows the empty now-singing prompt and the join QR; the kiosk (/kiosk/event/<event id>) is on its search screen.',
      ['host', 'stage', 'kiosk']
    )

    await stage.page.keyboard.press('q')
    const bigQr = stage.page.locator('[aria-labelledby="qr-modal-title"]')
    await bigQr.waitFor({ timeout: 5000 })
    await runner.snap(
      'stage-big-qr',
      'The host pops the big QR on the TV',
      'Pressing Q on the stage display opens the full-screen join QR for the back of the room.',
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
      'A walk-in joins from the landing page and browses by artist',
      'The show code on the landing page opens tonight\'s songbook; the By Artist tab groups songs under each artist.',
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
      'The walk-in picks which disc of Africa to sing',
      'Two tracks of the same song collapse into one row; the request sheet\'s version picker lists both discs and the walk-in picks ZM-2042.',
      ['walk-in']
    )
    await singerCloseRequestSheet(walkIn)
    const walkInRequest = await singerSubmitSong(walkIn, { singerName: 'Jordan Doors', songIndex: 0 })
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
      'A guest with the songbook link joins the live show',
      'On the book\'s share link (/book/<public id>) there is no show yet, so Enter Show Code opens Join Tonight\'s Show.',
      ['linked']
    )
    await joinDialog.locator('button[type="submit"]').click()
    await joinDialog.waitFor({ state: 'hidden', timeout: 15000 })
    // The book page attaches the show in place: the header now shows the live queue button.
    await linked.page.getByTestId('singer-queue-button').waitFor({ timeout: 15000 })
    await linked.page.waitForTimeout(600)
    const linkedRequest = await singerSubmitSong(linked, { singerName: 'Casey Doors', songIndex: 1 })
    assert.ok(linkedRequest.ok, `Linked guest request accepted (${linkedRequest.status})`)

    // 4. The linked guest fixes their screen name from the queue
    await singerOpenQueueModal(linked)
    const queueModal = linked.page.locator('[aria-labelledby="singer-queue-title"]')
    await queueModal.getByRole('button', { name: 'Change name' }).first().click()
    const nameDialog = linked.page.locator('[aria-labelledby="screen-name-modal-title"]')
    await nameDialog.waitFor()
    await nameDialog.getByPlaceholder(/Rockin Sarah/).fill('Casey D')
    await runner.snap(
      'change-screen-name',
      'A guest changes their screen name',
      'Change name in the queue drawer opens the screen-name dialog.',
      ['linked']
    )
    await nameDialog.locator('button[type="submit"]').click()
    await nameDialog.waitFor({ state: 'hidden', timeout: 10000 })
    await singerCloseQueueModal(linked)

    // 5. The host fixes the walk-in's request details
    await hostSelectTab(host, 'active')
    const card = host.page.locator('.kj-request-card, .card').filter({ hasText: 'Jordan Doors' }).first()
    await card.waitFor({ timeout: 15000 })
    await card.getByRole('button', { name: 'More actions for Jordan Doors' }).click()
    await host.page.locator('.kj-action-item').filter({ hasText: 'Edit request details' }).first().click()
    const editDialog = host.page.locator('[aria-labelledby="edit-request-modal-title"]')
    await editDialog.waitFor()
    await editDialog.getByPlaceholder('Enter singer name...').fill('Jordan D.')
    await runner.snap(
      'host-edits-request',
      'The host corrects a request',
      'Edit request details: singer name, song, artist and notes.',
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
    await stage.page.getByText('Jordan D.').first().waitFor({ timeout: 15000 })
    await runner.snap(
      'edited-request-everywhere',
      'The correction shows on the host queue and the TV',
      'Jordan D. replaces Jordan Doors in the host queue and on the stage display.',
      ['host', 'stage', 'walk-in']
    )
  } finally {
    if (show?.eventId) await hostDeleteEventViaApi(host, show.eventId, [stage, kiosk, walkIn, linked])
    if (book?.id) await hostDeleteSongbookViaApi(host, book.id)
  }
}
