import { useState, useEffect, useRef, useCallback, useMemo } from 'preact/hooks'
import { useQueuePolling } from '../../hooks/useQueuePolling.js'
import { useTransparentBody } from '../../hooks/useTransparentBody.js'
import { diffNowPlaying, formatOverlayPitch, parseOverlayParams } from './overlayState.js'
import './Overlays.css'

const POLL_INTERVAL_MS = 3500
const EXIT_ANIMATION_MS = 320

export function OverlayNowPlaying({ eventId }) {
    useTransparentBody(true)

    const search = typeof window !== 'undefined' ? window.location.search : ''
    const { duration } = useMemo(() => parseOverlayParams(search), [search])

    const [activeRequest, setActiveRequest] = useState(null)
    const [visible, setVisible] = useState(false)
    const [closing, setClosing] = useState(false)

    const prevUpNextIdRef = useRef(undefined)
    const latestCurrentRef = useRef(null)
    const latestEndedRef = useRef(false)
    const visibleRef = useRef(false)
    const hideTimerRef = useRef(null)
    const closeTimerRef = useRef(null)

    const clearTimers = useCallback(() => {
        if (hideTimerRef.current) {
            clearTimeout(hideTimerRef.current)
            hideTimerRef.current = null
        }
        if (closeTimerRef.current) {
            clearTimeout(closeTimerRef.current)
            closeTimerRef.current = null
        }
    }, [])

    const dismissCard = useCallback(() => {
        clearTimers()
        if (!visibleRef.current) return
        setClosing(true)
        closeTimerRef.current = setTimeout(() => {
            visibleRef.current = false
            setVisible(false)
            setClosing(false)
        }, EXIT_ANIMATION_MS)
    }, [clearTimers])

    const triggerDisplay = useCallback((req) => {
        if (!req || latestEndedRef.current) return
        clearTimers()
        setActiveRequest(req)
        setClosing(false)
        visibleRef.current = true
        setVisible(true)
        if (duration > 0) {
            hideTimerRef.current = setTimeout(() => {
                setClosing(true)
                closeTimerRef.current = setTimeout(() => {
                    visibleRef.current = false
                    setVisible(false)
                    setClosing(false)
                }, EXIT_ANIMATION_MS)
            }, duration * 1000)
        }
    }, [clearTimers, duration])

    const handleQueueData = useCallback((data) => {
        if (!data) return
        const isEnded = data.event_status === 'ended'
        latestEndedRef.current = isEnded
        if (isEnded) {
            latestCurrentRef.current = null
            prevUpNextIdRef.current = null
            dismissCard()
            return
        }

        const { current, changed, nextUpNextId } = diffNowPlaying(
            prevUpNextIdRef.current,
            data.queue || []
        )
        prevUpNextIdRef.current = nextUpNextId
        latestCurrentRef.current = current

        if (!current) {
            dismissCard()
            return
        }
        if (changed) {
            triggerDisplay(current)
        } else if (visible) {
            setActiveRequest(current)
        }
    }, [dismissCard, triggerDisplay, visible])

    useQueuePolling({
        endpoint: eventId ? `/events/${eventId}/queue` : null,
        interval: POLL_INTERVAL_MS,
        trackVisibility: false,
        onData: handleQueueData,
    })

    // Re-trigger the lower-third when OBS activates or unhides this Browser Source.
    useEffect(() => {
        if (typeof window === 'undefined' || typeof document === 'undefined') return undefined
        const onSceneShow = () => {
            if (latestCurrentRef.current && !latestEndedRef.current) {
                triggerDisplay(latestCurrentRef.current)
            }
        }
        const onVisibility = () => {
            if (!document.hidden) onSceneShow()
        }
        const onObsActive = (event) => {
            if (event?.detail?.active === true) onSceneShow()
        }
        document.addEventListener('visibilitychange', onVisibility)
        window.addEventListener('obsSourceActiveChanged', onObsActive)
        return () => {
            document.removeEventListener('visibilitychange', onVisibility)
            window.removeEventListener('obsSourceActiveChanged', onObsActive)
        }
    }, [triggerDisplay])

    useEffect(() => () => clearTimers(), [clearTimers])

    const pitchLabel = formatOverlayPitch(activeRequest?.key_change)

    return (
        <div class="obs-overlay-canvas" data-testid="obs-overlay-now-playing">
            {activeRequest && (
                <aside
                    class="obs-lower-third"
                    hidden={!visible}
                    data-closing={closing ? '' : undefined}
                    aria-live="polite"
                >
                    <div class="obs-lt-eyebrow">
                        <span class="obs-lt-badge">ON STAGE</span>
                        {pitchLabel && <span class="obs-lt-key">Key {pitchLabel}</span>}
                        {activeRequest.is_write_in && <span class="obs-lt-tag">Write-in</span>}
                    </div>
                    <h1 class="obs-lt-singer">{activeRequest.singer_name}</h1>
                    <div class="obs-lt-song">
                        <span class="obs-lt-title">{activeRequest.song_title}</span>
                        {activeRequest.song_artist && (
                            <span class="obs-lt-artist">by {activeRequest.song_artist}</span>
                        )}
                    </div>
                </aside>
            )}
        </div>
    )
}
