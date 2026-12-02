import { describe, it } from 'node:test'
import assert from 'node:assert/strict'
import {
    buildObsUrls,
    diffNowPlaying,
    diffOverlayAlerts,
    formatOverlayPitch,
    parseOverlayParams,
    selectTickerItems,
} from './overlayState.js'

describe('OBS overlay state helpers', () => {
    it('parses and clamps query parameters', () => {
        assert.deepEqual(parseOverlayParams(''), {
            duration: 12,
            alertDuration: 6,
            pos: 'bottom',
            limit: 4,
            includeJoined: false,
        })
        assert.deepEqual(parseOverlayParams('?duration=0&pos=top&limit=99&joined=1'), {
            duration: 0,
            alertDuration: 2,
            pos: 'top',
            limit: 8,
            includeJoined: true,
        })
        assert.equal(parseOverlayParams('?duration=bad').duration, 12)
    })

    it('formats pitch labels consistently', () => {
        assert.equal(formatOverlayPitch(0), '')
        assert.equal(formatOverlayPitch(null), '')
        assert.equal(formatOverlayPitch(2), '+2♯')
        assert.equal(formatOverlayPitch(-3), '-3♭')
    })

    it('diffs Now Playing up_next changes cleanly', () => {
        const queue = [
            { id: 'r1', singer_name: 'Alice', song_title: 'Dreams', status: 'up_next' },
            { id: 'r2', singer_name: 'Bob', song_title: 'Africa', status: 'accepted' },
        ]
        const first = diffNowPlaying(undefined, queue)
        assert.equal(first.changed, true)
        assert.equal(first.current.id, 'r1')
        assert.equal(first.nextUpNextId, 'r1')

        const same = diffNowPlaying(first.nextUpNextId, queue)
        assert.equal(same.changed, false)
        assert.equal(same.current.id, 'r1')

        const next = diffNowPlaying(first.nextUpNextId, [
            { id: 'r2', singer_name: 'Bob', song_title: 'Africa', status: 'up_next' },
        ])
        assert.equal(next.changed, true)
        assert.equal(next.current.id, 'r2')

        const cleared = diffNowPlaying(next.nextUpNextId, [
            { id: 'r3', singer_name: 'Charlie', song_title: 'Creep', status: 'accepted' },
        ])
        assert.equal(cleared.changed, false)
        assert.equal(cleared.current, null)
        assert.equal(cleared.nextUpNextId, null)
    })

    it('seeds alerts silently and emits on_deck by default with opt-in joined', () => {
        const initialQueue = [
            { id: 'r1', singer_name: 'Alice', song_title: 'Dreams', status: 'up_next' },
            { id: 'r2', singer_name: 'Bob', song_title: 'Africa', status: 'accepted' },
        ]
        const seed = diffOverlayAlerts(null, initialQueue)
        assert.equal(seed.alerts.length, 0)
        assert.equal(seed.snapshot.onDeckId, 'r2')

        // New singer joins behind Bob -> suppressed by default
        const withJoin = [
            ...initialQueue,
            { id: 'r3', singer_name: 'Charlie', song_title: 'Creep', status: 'accepted' },
        ]
        const suppressed = diffOverlayAlerts(seed.snapshot, withJoin, { includeJoined: false })
        assert.equal(suppressed.alerts.length, 0)

        // With ?joined=1 -> emits joined alert
        const optedIn = diffOverlayAlerts(seed.snapshot, withJoin, { includeJoined: true })
        assert.equal(optedIn.alerts.length, 1)
        assert.equal(optedIn.alerts[0].kind, 'joined')
        assert.equal(optedIn.alerts[0].request.id, 'r3')

        // Bob is called to stage -> Charlie becomes ON DECK
        const promoted = diffOverlayAlerts(suppressed.snapshot, [
            { id: 'r2', singer_name: 'Bob', song_title: 'Africa', status: 'up_next' },
            { id: 'r3', singer_name: 'Charlie', song_title: 'Creep', status: 'accepted' },
        ])
        assert.equal(promoted.alerts.length, 1)
        assert.equal(promoted.alerts[0].kind, 'on_deck')
        assert.equal(promoted.alerts[0].request.id, 'r3')
    })

    it('selects ticker items and builds copyable OBS URLs without stage ?transparent=1', () => {
        const queue = [
            { id: 'r1', singer_name: 'Alice', status: 'up_next' },
            { id: 'r2', singer_name: 'Bob', status: 'accepted' },
            { id: 'r3', singer_name: 'Charlie', status: 'accepted' },
            { id: 'r4', singer_name: 'Dave', status: 'accepted' },
        ]
        const ticker = selectTickerItems(queue, 2)
        assert.equal(ticker.onStage.id, 'r1')
        assert.deepEqual(ticker.upcoming.map(u => u.id), ['r2', 'r3'])
        assert.equal(ticker.remaining, 1)

        const urls = buildObsUrls('https://micup.live', 'evt_123', {
            nowPlayingDuration: 0,
            tickerPos: 'top',
            alertsIncludeJoined: true,
        })
        assert.equal(urls.stage, 'https://micup.live/stage/event/evt_123')
        assert.equal(urls.nowPlaying, 'https://micup.live/overlay/evt_123/now-playing?duration=0')
        assert.equal(urls.ticker, 'https://micup.live/overlay/evt_123/ticker?pos=top')
        assert.equal(urls.alerts, 'https://micup.live/overlay/evt_123/alerts?joined=1')
        assert.equal(urls.dock, 'https://micup.live/kj/queue/event/evt_123?dock=1')
    })
})
