import { useState, useEffect, useRef, useCallback } from 'preact/hooks'
import { useQueuePolling } from '../hooks/useQueuePolling.js'
import { splitStage } from '../components/ui/status.js'
import {
    StageAnnouncementBanner,
    StageBody,
    StageEnded,
    StageHeader,
} from './StageSections.jsx'
import {
    buildJoinUrl,
    clearShakeTimeout,
    getStageOrigin,
    mapStageEvent,
    toggleStageFullscreen,
    updateRotationShake,
} from './stageHelpers.js'

/** Stage TV poll interval; matches the host console so both stay in step. */
export const STAGE_POLL_INTERVAL_MS = 3500

export function Stage({ id }) {
    const [queue, setQueue] = useState([])
    const [event, setEvent] = useState(null)
    const [currentTime, setCurrentTime] = useState('')
    const [showQrModal, setShowQrModal] = useState(false)
    const [isShaking, setIsShaking] = useState(false)
    const [hasLoaded, setHasLoaded] = useState(false)
    const prevRotationRef = useRef(null)
    const shakeTimeoutRef = useRef(null)

    useEffect(() => {
        setHasLoaded(false)
    }, [id])

    useEffect(() => {
        const updateClock = () => {
            setCurrentTime(new Date().toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' }))
        }
        updateClock()
        const interval = setInterval(updateClock, 1000)
        return () => clearInterval(interval)
    }, [])

    // Keyboard-only controls for whoever sets up the TV: F = fullscreen, Q = big QR.
    useEffect(() => {
        if (typeof window === 'undefined' || !window.addEventListener) return undefined
        const onKey = (e) => {
            if (e.target?.closest?.('input, textarea, select')) return
            if (e.key === 'f' || e.key === 'F') toggleStageFullscreen()
            if (e.key === 'q' || e.key === 'Q') setShowQrModal(prev => !prev)
        }
        window.addEventListener('keydown', onKey)
        return () => window.removeEventListener('keydown', onKey)
    }, [])

    const handleQueueData = useCallback((data) => {
        if (!data) return
        const newQueue = data.queue || []
        updateRotationShake(prevRotationRef, shakeTimeoutRef, newQueue, setIsShaking)
        setQueue(newQueue)
        setEvent(mapStageEvent(data))
        setHasLoaded(true)
    }, [])

    const { loading } = useQueuePolling({
        endpoint: id ? `/events/${id}/queue` : null,
        interval: STAGE_POLL_INTERVAL_MS,
        useSince: false,
        onData: handleQueueData,
        onError: (err) => {
            console.warn('Stage poll error', err)
            setHasLoaded(true)
        },
    })

    useEffect(() => () => clearShakeTimeout(shakeTimeoutRef), [])

    const { onStage, line } = splitStage(queue)
    const joinCode = event?.join_code || ''
    const joinUrl = buildJoinUrl(getStageOrigin(), joinCode, event?.id, id)
    const isEnded = event?.status === 'ended'

    return (
        <div class="stage-view" data-testid="stage-view">
            <StageHeader event={event} lineLength={line.length} currentTime={currentTime} />
            {isEnded ? <StageEnded event={event} /> : <StageBody
                isLoading={!hasLoaded && loading}
                onStage={onStage}
                line={line}
                isShaking={isShaking}
                joinUrl={joinUrl}
                joinCode={joinCode}
                showQrModal={showQrModal}
                onToggleEnlarge={setShowQrModal}
            />}
            {!isEnded && <StageAnnouncementBanner announcement={event?.announcement} />}
        </div>
    )
}
