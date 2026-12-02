import { splitStage } from '../../components/ui/status.js'

const DEFAULT_DURATION_SEC = 12
const DEFAULT_ALERT_DURATION_SEC = 6
const DEFAULT_TICKER_LIMIT = 4

function clampInt(raw, fallback, min, max) {
    if (raw === null || raw === undefined || raw === '') return fallback
    const parsed = Number.parseInt(raw, 10)
    if (!Number.isFinite(parsed)) return fallback
    return Math.min(max, Math.max(min, parsed))
}

/**
 * Parse query parameters shared by OBS overlay routes.
 * - `?duration=12` (Now Playing: 0..300s, 0 = stay visible while up_next is active)
 * - `?duration=6` (Alerts: 2..30s)
 * - `?pos=top|bottom` (Ticker: default bottom)
 * - `?limit=4` (Ticker: 1..8 upcoming singers)
 * - `?joined=1` (Alerts: opt-in to new queue joins in addition to on_deck)
 */
export function parseOverlayParams(search = '') {
    const params = new URLSearchParams(search.startsWith('?') ? search : `?${search}`)
    const pos = params.get('pos') === 'top' ? 'top' : 'bottom'
    const joinedRaw = params.get('joined')
    return {
        duration: clampInt(params.get('duration'), DEFAULT_DURATION_SEC, 0, 300),
        alertDuration: clampInt(params.get('duration'), DEFAULT_ALERT_DURATION_SEC, 2, 30),
        pos,
        limit: clampInt(params.get('limit'), DEFAULT_TICKER_LIMIT, 1, 8),
        includeJoined: joinedRaw === '1' || joinedRaw === 'true',
    }
}

export function formatOverlayPitch(keyChange) {
    if (!keyChange) return ''
    return keyChange > 0 ? `+${keyChange}♯` : `${keyChange}♭`
}

/**
 * Diff the current `up_next` singer for the Now Playing lower-third.
 * Initial load with an active `up_next` singer triggers `changed: true` so the
 * host can immediately see and position the lower-third in OBS.
 */
export function diffNowPlaying(prevUpNextId, queue = []) {
    const { onStage } = splitStage(queue)
    const current = onStage[0] || null
    const nextUpNextId = current?.id ?? null
    const changed = Boolean(current) && (prevUpNextId === undefined || prevUpNextId !== current.id)
    return { current, changed, nextUpNextId }
}

/**
 * Diff `on_deck` (head of `accepted`) and optional newly accepted requests for
 * `/overlay/:eventId/alerts`. Seeds silently when `prevSnapshot === null`.
 */
export function diffOverlayAlerts(
    prevSnapshot,
    queue = [],
    { includeJoined = false, maxJoinBurst = 3 } = {}
) {
    const { line } = splitStage(queue)
    const onDeck = line[0] || null
    const onDeckId = onDeck?.id ?? null
    const knownIds = new Set(queue.map(q => q?.id).filter(Boolean))

    if (prevSnapshot === null) {
        return {
            alerts: [],
            snapshot: { onDeckId, knownIds },
        }
    }

    const alerts = []
    if (onDeck && onDeckId !== prevSnapshot.onDeckId) {
        alerts.push({
            id: `on_deck:${onDeckId}`,
            kind: 'on_deck',
            request: onDeck,
        })
    }

    if (includeJoined) {
        const joined = line
            .filter(item => item?.id && !prevSnapshot.knownIds.has(item.id) && item.id !== onDeckId)
            .slice(0, maxJoinBurst)
        for (const req of joined) {
            alerts.push({
                id: `joined:${req.id}`,
                kind: 'joined',
                request: req,
            })
        }
    }

    return {
        alerts,
        snapshot: { onDeckId, knownIds },
    }
}

/**
 * Select the current stage singer and upcoming rotation items for the ticker.
 */
export function selectTickerItems(queue = [], limit = DEFAULT_TICKER_LIMIT) {
    const { onStage, line } = splitStage(queue)
    const onStageItem = onStage[0] || null
    const upcomingAll = onStageItem ? [...onStage.slice(1), ...line] : [...line]
    const upcoming = upcomingAll.slice(0, limit)
    const remaining = Math.max(0, upcomingAll.length - upcoming.length)
    return {
        onStage: onStageItem,
        upcoming,
        remaining,
        totalInLine: line.length,
    }
}

/**
 * Build copyable OBS Browser Source & Custom Browser Dock URLs for an event.
 */
export function buildObsUrls(
    origin,
    eventId,
    { nowPlayingDuration = DEFAULT_DURATION_SEC, tickerPos = 'bottom', alertsIncludeJoined = false } = {}
) {
    const base = (origin || 'https://micup.live').replace(/\/$/, '')
    const encodedId = encodeURIComponent(eventId || '')
    const nowPlayingParams = new URLSearchParams()
    if (nowPlayingDuration !== DEFAULT_DURATION_SEC) {
        nowPlayingParams.set('duration', String(nowPlayingDuration))
    }
    const nowPlayingQuery = nowPlayingParams.toString()

    const tickerParams = new URLSearchParams()
    tickerParams.set('pos', tickerPos === 'top' ? 'top' : 'bottom')

    const alertsParams = new URLSearchParams()
    if (alertsIncludeJoined) {
        alertsParams.set('joined', '1')
    }
    const alertsQuery = alertsParams.toString()

    return {
        stage: `${base}/stage/event/${encodedId}`,
        nowPlaying: `${base}/overlay/${encodedId}/now-playing${nowPlayingQuery ? `?${nowPlayingQuery}` : ''}`,
        ticker: `${base}/overlay/${encodedId}/ticker?${tickerParams.toString()}`,
        alerts: `${base}/overlay/${encodedId}/alerts${alertsQuery ? `?${alertsQuery}` : ''}`,
        dock: `${base}/kj/queue/event/${encodedId}?dock=1`,
    }
}
