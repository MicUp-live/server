import { useState, useEffect } from 'preact/hooks'
import { useSingerQueue } from './singerQueue/hooks/useSingerQueue.js'
import { SingerScreenNameBanner } from './singerQueue/components/SingerScreenNameBanner.jsx'
import { SingerDeclinedRequests } from './singerQueue/components/SingerDeclinedRequests.jsx'
import { SingerActiveRequests } from './singerQueue/components/SingerActiveRequests.jsx'
import { ReplaceSongModal } from './singerQueue/components/ReplaceSongModal.jsx'
import { SingerSungRequests } from './singerQueue/components/SingerSungRequests.jsx'
import { SingerPublicRotation } from './singerQueue/components/SingerPublicRotation.jsx'
import { EditScreenNameModal } from './EditScreenNameModal.jsx'
import { ShowStatusBanner } from './ShowStatusBanner.jsx'
import { getShowStatusInfo } from '../utils/showStatus.js'
import { shouldShowIosInstallHint, IOS_INSTALL_HINT_DISMISSED_KEY } from '../utils/notifications.js'
import { Sheet } from './ui/Sheet.jsx'
import { Button } from './ui/Button.jsx'
import { Icon } from './ui/Icon.jsx'
import './singerQueue/singerQueue.css'
import './SingerDialogs.css'

function SingerAlertToggle({ alertsEnabled, onToggle }) {
    const label = alertsEnabled ? 'Stage alerts on' : 'Stage alerts off'
    const title = alertsEnabled ? 'Click to turn off stage alerts' : 'Click to enable stage alerts'
    return (
        <button
            type="button"
            onClick={onToggle}
            class={`ui-btn ui-btn--ghost ui-btn--sm ui-btn--icon-only${alertsEnabled ? ' is-on' : ''}`}
            title={title}
            aria-label={label}
            aria-pressed={alertsEnabled ? 'true' : 'false'}
        >
            <Icon name={alertsEnabled ? 'bell' : 'bellOff'} size={18} />
        </button>
    )
}

export function SingerQueueModal({
    songbookId,
    songbookName,
    eventId,
    eventName,
    eventStatus,
    venueName,
    rotationMode,
    autoAccept,
    allowSongReplacement = false,
    allowKeyChange = true,
    allowWriteIns = false,
    isOpen,
    onClose,
    onEventJoined,
    onEventStatusChange,
    onReRequest,
}) {
    const [replaceTarget, setReplaceTarget] = useState(null)
    const [iosHintDismissed, setIosHintDismissed] = useState(() => {
        try {
            return typeof localStorage !== 'undefined' && localStorage.getItem(IOS_INSTALL_HINT_DISMISSED_KEY) === '1'
        } catch {
            return false
        }
    })
    useEffect(() => {
        if (!isOpen) setReplaceTarget(null)
    }, [isOpen])
    const {
        screenName,
        setScreenNameState,
        showScreenNameModal,
        setShowScreenNameModal,
        queue,
        loading,
        eventStatus: liveEventStatus,
        allowSongReplacement: liveAllowSongReplacement,
        noEvent,
        joinCodeInput,
        setJoinCodeInput,
        joining,
        alertsEnabled,
        toggleAlerts,
        myRequests,
        setMyRequests,
        activeRequests,
        completedRequests,
        declinedRequests,
        dismissDeclinedRequest,
        cancelMyRequest,
        replaceMyRequestSong,
        handleJoin,
    } = useSingerQueue({ songbookId, eventId, eventStatus, allowSongReplacement, isOpen, onClose, onEventJoined, onEventStatusChange })

    if (!isOpen) return null

    const effectiveStatus = liveEventStatus || eventStatus
    const statusInfo = getShowStatusInfo(effectiveStatus)
    const displayTitle = venueName ? `${venueName} — ${eventName || 'Show'}` : (eventName || songbookName || 'Live Queue')
    const canAlert = !statusInfo.isEnded && typeof window !== 'undefined' && 'Notification' in window
    const showIosHint = !statusInfo.isEnded && !iosHintDismissed && activeRequests.length > 0 && shouldShowIosInstallHint()
    const dismissIosHint = () => {
        setIosHintDismissed(true)
        try {
            localStorage.setItem(IOS_INSTALL_HINT_DISMISSED_KEY, '1')
        } catch {}
    }
    const nestedOpen = showScreenNameModal || Boolean(replaceTarget)
    const statusClass = `singer-drawer__status${statusInfo.isPaused ? ' is-paused' : ''}${statusInfo.isEnded ? ' is-ended' : ''}`

    return (
        <>
            <Sheet
                open
                size="lg"
                eyebrow={
                    <span class={statusClass}>
                        <span class="singer-drawer__dot" aria-hidden="true" />
                        <span>{statusInfo.queueHeaderLabel}</span>
                    </span>
                }
                title={displayTitle}
                labelledBy="singer-queue-title"
                closeLabel="Close drawer"
                headerActions={canAlert ? <SingerAlertToggle alertsEnabled={alertsEnabled} onToggle={toggleAlerts} /> : null}
                onClose={() => { if (!nestedOpen) onClose() }}
                footer={
                    <div class="singer-drawer__footer-split">
                        <span>{statusInfo.queueFooterMessage}</span>
                        <Button type="button" variant="secondary" size="sm" onClick={onClose}>
                            Close
                        </Button>
                    </div>
                }
            >
                <div class="singer-dialog-stack">
                    <ShowStatusBanner status={effectiveStatus} compact />

                    {showIosHint && (
                        <div class="singer-pwa-hint" role="note">
                            <span>Want lock-screen alerts on iPhone? Tap <strong>Share</strong> → <strong>Add to Home Screen</strong>.</span>
                            <button type="button" class="singer-link-btn" onClick={dismissIosHint} aria-label="Dismiss Home Screen hint">
                                Dismiss
                            </button>
                        </div>
                    )}

                    <SingerScreenNameBanner
                        screenName={screenName || activeRequests[0]?.singer_name || completedRequests[0]?.singer_name || ''}
                        onOpenEdit={() => setShowScreenNameModal(true)}
                    />

                    <SingerDeclinedRequests
                        declinedRequests={declinedRequests}
                        onDismiss={dismissDeclinedRequest}
                    />

                    <SingerActiveRequests
                        activeRequests={activeRequests}
                        queue={queue}
                        eventStatus={effectiveStatus}
                        allowSongReplacement={liveAllowSongReplacement}
                        onReplaceSong={(req) => setReplaceTarget(req)}
                        onCancelRequest={cancelMyRequest}
                    />

                    <SingerSungRequests
                        completedRequests={completedRequests}
                        eventStatus={effectiveStatus}
                        onRequestsChange={() => setMyRequests([...myRequests])}
                        onReRequest={onReRequest}
                    />

                    <SingerPublicRotation
                        loading={loading}
                        noEvent={noEvent}
                        queue={queue}
                        eventStatus={effectiveStatus}
                        joinCodeInput={joinCodeInput}
                        onJoinCodeInput={setJoinCodeInput}
                        onJoin={handleJoin}
                        joining={joining}
                    />
                </div>
            </Sheet>

            <EditScreenNameModal
                isOpen={showScreenNameModal}
                onClose={() => setShowScreenNameModal(false)}
                onUpdated={(newName) => setScreenNameState(newName)}
            />

            <ReplaceSongModal
                request={replaceTarget}
                allowKeyChange={allowKeyChange}
                allowWriteIns={allowWriteIns}
                onClose={() => setReplaceTarget(null)}
                onSubmit={replaceMyRequestSong}
            />
        </>
    )
}
