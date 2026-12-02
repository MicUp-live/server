import { useState, useEffect, useRef, useCallback, useMemo } from 'preact/hooks'
import { useQueuePolling } from '../../hooks/useQueuePolling.js'
import { useTransparentBody } from '../../hooks/useTransparentBody.js'
import { diffOverlayAlerts, parseOverlayParams } from './overlayState.js'
import './Overlays.css'

const POLL_INTERVAL_MS = 3500
const EXIT_ANIMATION_MS = 300
const MAX_QUEUED_ALERTS = 5

export function OverlayAlerts({ eventId }) {
    useTransparentBody(true)

    const search = typeof window !== 'undefined' ? window.location.search : ''
    const { alertDuration, includeJoined } = useMemo(() => parseOverlayParams(search), [search])

    const [activeAlert, setActiveAlert] = useState(null)
    const [visible, setVisible] = useState(false)
    const [closing, setClosing] = useState(false)

    const snapshotRef = useRef(null)
    const pendingRef = useRef([])
    const activeAlertRef = useRef(null)
    const showTimerRef = useRef(null)
    const closeTimerRef = useRef(null)

    const pumpTimerRef = useRef(null)

    const clearTimers = useCallback(() => {
        if (showTimerRef.current) {
            clearTimeout(showTimerRef.current)
            showTimerRef.current = null
        }
        if (closeTimerRef.current) {
            clearTimeout(closeTimerRef.current)
            closeTimerRef.current = null
        }
        if (pumpTimerRef.current) {
            clearTimeout(pumpTimerRef.current)
            pumpTimerRef.current = null
        }
    }, [])

    const pumpQueue = useCallback(() => {
        if (activeAlertRef.current || pendingRef.current.length === 0) return
        const next = pendingRef.current.shift()
        activeAlertRef.current = next
        setActiveAlert(next)
        setClosing(false)
        setVisible(true)

        showTimerRef.current = setTimeout(() => {
            setClosing(true)
            closeTimerRef.current = setTimeout(() => {
                activeAlertRef.current = null
                setVisible(false)
                setClosing(false)
                // Yield one frame so [hidden] commits before @starting-style replays on the next alert.
                pumpTimerRef.current = setTimeout(() => {
                    pumpTimerRef.current = null
                    pumpQueue()
                }, 30)
            }, EXIT_ANIMATION_MS)
        }, alertDuration * 1000)
    }, [alertDuration])

    const handleQueueData = useCallback((data) => {
        if (!data) return
        if (data.event_status === 'ended') {
            clearTimers()
            pendingRef.current = []
            activeAlertRef.current = null
            setVisible(false)
            setClosing(false)
            setActiveAlert(null)
            return
        }

        const { alerts, snapshot } = diffOverlayAlerts(
            snapshotRef.current,
            data.queue || [],
            { includeJoined }
        )
        snapshotRef.current = snapshot
        if (alerts.length === 0) return

        for (const alert of alerts) {
            if (pendingRef.current.length >= MAX_QUEUED_ALERTS) break
            pendingRef.current.push(alert)
        }
        pumpQueue()
    }, [clearTimers, includeJoined, pumpQueue])

    useQueuePolling({
        endpoint: eventId ? `/events/${eventId}/queue` : null,
        interval: POLL_INTERVAL_MS,
        trackVisibility: false,
        onData: handleQueueData,
    })

    useEffect(() => () => clearTimers(), [clearTimers])

    return (
        <div class="obs-overlay-canvas" data-testid="obs-overlay-alerts">
            {activeAlert && (
                <aside
                    class={`obs-alert-card${activeAlert.kind === 'joined' ? ' obs-alert-card--joined' : ''}`}
                    hidden={!visible}
                    data-closing={closing ? '' : undefined}
                    aria-live="polite"
                >
                    <div class="obs-alert-eyebrow">
                        {activeAlert.kind === 'on_deck' ? 'ON DECK NEXT' : 'ADDED TO QUEUE'}
                    </div>
                    <div class="obs-alert-singer">{activeAlert.request.singer_name}</div>
                    <div class="obs-alert-song">
                        {activeAlert.request.song_title}
                        {activeAlert.request.song_artist ? ` — ${activeAlert.request.song_artist}` : ''}
                    </div>
                </aside>
            )}
        </div>
    )
}
