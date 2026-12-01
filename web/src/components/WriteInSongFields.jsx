import { Icon } from './ui/Icon.jsx'
import './SingerDialogs.css'

/**
 * Editable song title & artist inputs shown when submitting a custom write-in request.
 */
export function WriteInSongFields({ writeInTitle, setWriteInTitle, writeInArtist, setWriteInArtist }) {
    return (
        <div class="singer-dialog-stack singer-dialog-stack--sm">
            <div>
                <label htmlFor="write-in-song-title" class="singer-dialog-label">
                    Song Title <span class="singer-dialog-required">*</span>
                </label>
                <input
                    id="write-in-song-title"
                    type="text"
                    class="singer-dialog-input singer-dialog-input--sm"
                    placeholder="e.g. Pink Pony Club"
                    value={writeInTitle}
                    onInput={e => setWriteInTitle(e.target.value)}
                    maxLength={150}
                    required
                />
            </div>
            <div>
                <label htmlFor="write-in-song-artist" class="singer-dialog-label">
                    Artist <span class="singer-dialog-optional">(optional)</span>
                </label>
                <input
                    id="write-in-song-artist"
                    type="text"
                    class="singer-dialog-input singer-dialog-input--sm"
                    placeholder="e.g. Chappell Roan"
                    value={writeInArtist}
                    onInput={e => setWriteInArtist(e.target.value)}
                    maxLength={150}
                />
            </div>
        </div>
    )
}

export function StageAlertsOptIn({ stageAlerts, setStageAlerts }) {
    if (typeof window === 'undefined' || !('Notification' in window)) return null
    return (
        <div class="singer-alerts-optin">
            <input
                id="request-stage-alerts"
                type="checkbox"
                class="singer-alerts-optin__check"
                checked={stageAlerts}
                onChange={e => setStageAlerts(e.target.checked)}
            />
            <label htmlFor="request-stage-alerts" class="singer-alerts-optin__label">
                <span class="singer-alerts-optin__title">
                    <Icon name="bell" size={14} />
                    <span>Stage Alerts</span>
                </span>
                <span class="singer-alerts-optin__desc">
                    Buzz and notify my device when I'm called to the stage
                </span>
            </label>
        </div>
    )
}
