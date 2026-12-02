import { useState, useEffect, useCallback, useMemo } from 'preact/hooks'
import QRCode from 'qrcode'
import { useQueuePolling } from '../../hooks/useQueuePolling.js'
import { useTransparentBody } from '../../hooks/useTransparentBody.js'
import { buildJoinUrl, getStageOrigin, mapStageEvent } from '../stageHelpers.js'
import { parseOverlayParams, selectTickerItems } from './overlayState.js'
import './Overlays.css'

const POLL_INTERVAL_MS = 3500

export function OverlayTicker({ eventId }) {
    useTransparentBody(true)

    const search = typeof window !== 'undefined' ? window.location.search : ''
    const { pos, limit } = useMemo(() => parseOverlayParams(search), [search])

    const [queue, setQueue] = useState([])
    const [event, setEvent] = useState(null)
    const [qrDataUrl, setQrDataUrl] = useState('')

    const handleQueueData = useCallback((data) => {
        if (!data) return
        setQueue(data.queue || [])
        setEvent(mapStageEvent(data))
    }, [])

    useQueuePolling({
        endpoint: eventId ? `/events/${eventId}/queue` : null,
        interval: POLL_INTERVAL_MS,
        trackVisibility: true,
        onData: handleQueueData,
    })

    const joinCode = event?.join_code || ''
    const joinUrl = buildJoinUrl(getStageOrigin(), joinCode, event?.id, eventId)

    useEffect(() => {
        if (!joinUrl) return undefined
        let active = true
        QRCode.toDataURL(joinUrl, {
            width: 160,
            margin: 1,
            errorCorrectionLevel: 'M',
            color: {
                dark: '#090d16', // check-tokens-ignore: qrcode library requires hex color strings
                light: '#ffffff', // check-tokens-ignore: qrcode library requires hex color strings
            },
        })
            .then((url) => {
                if (active) setQrDataUrl(url)
            })
            .catch(() => {})
        return () => {
            active = false
        }
    }, [joinUrl])

    if (event?.status === 'ended') {
        return <div class="obs-overlay-canvas" data-testid="obs-overlay-ticker" />
    }

    const { upcoming, remaining } = selectTickerItems(queue, limit)
    const isPaused = event?.status === 'paused'

    return (
        <div class="obs-overlay-canvas" data-testid="obs-overlay-ticker">
            <aside class={`obs-ticker obs-ticker--${pos}`} aria-label="Upcoming karaoke rotation">
                <div class="obs-ticker-join">
                    {qrDataUrl && (
                        <div class="obs-ticker-qr">
                            <img src={qrDataUrl} alt={`Join code ${joinCode}`} width={40} height={40} />
                        </div>
                    )}
                    <div class="obs-ticker-code-wrap">
                        <span class="obs-ticker-label">Scan or enter</span>
                        <span class="obs-ticker-code">{joinCode || 'MICUP'}</span>
                    </div>
                </div>

                {isPaused && <span class="obs-ticker-paused">Requests paused</span>}

                <div class="obs-ticker-track">
                    <span class="obs-ticker-heading">Up Next</span>
                    {upcoming.length === 0 ? (
                        <span class="obs-ticker-empty">Queue open — scan to sing!</span>
                    ) : (
                        upcoming.map((item, idx) => (
                            <div
                                key={item.id}
                                class={`obs-ticker-chip${idx === 0 && item.status !== 'up_next' ? ' is-ondeck' : ''}`}
                            >
                                <span class="obs-ticker-pos">
                                    {idx === 0 && item.status !== 'up_next' ? 'ON DECK' : `#${idx + 1}`}
                                </span>
                                <span class="obs-ticker-singer">{item.singer_name}</span>
                                <span class="obs-ticker-song">{item.song_title}</span>
                            </div>
                        ))
                    )}
                    {remaining > 0 && <span class="obs-ticker-more">+{remaining} more</span>}
                </div>
            </aside>
        </div>
    )
}
